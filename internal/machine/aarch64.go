package machine

import (
	"encoding/binary"
	"fmt"
)

func reg(r Register) uint32 {
	if r > Extra && r != Zero {
		panic("register outside leaf ABI")
	}
	return uint32(r)
}
func three(d, x, y Register) uint32 { return reg(d) | reg(x)<<5 | reg(y)<<16 }

type relocation struct {
	at           int
	target       *Label
	width, shift int
}
type AArch64 struct {
	words  []uint32
	fixups []relocation
}

func (a *AArch64) Offset() int { return 4 * len(a.words) }
func (a *AArch64) Bind(l *Label) {
	if l.bound {
		panic("duplicate AArch64 label")
	}
	l.bound = true
	l.offset = len(a.words)
}
func (a *AArch64) emit(w uint32) { a.words = append(a.words, w) }
func (a *AArch64) branch(base uint32, l *Label, width, shift int) {
	a.fixups = append(a.fixups, relocation{len(a.words), l, width, shift})
	a.emit(base)
}
func (a *AArch64) Bytes() []byte {
	for _, r := range a.fixups {
		if !r.target.bound || r.target.offset >= len(a.words) {
			panic(fmt.Sprintf("unresolved AArch64 target at %d", r.at))
		}
		displacement := r.target.offset - r.at
		limit := 1 << (r.width - 1)
		if displacement < -limit || displacement >= limit {
			panic("AArch64 branch out of range")
		}
		a.words[r.at] |= uint32(displacement&((1<<r.width)-1)) << r.shift
	}
	data := make([]byte, len(a.words)*4)
	for i, w := range a.words {
		binary.LittleEndian.PutUint32(data[i*4:], w)
	}
	return data
}

func (c Condition) armCode() uint32 {
	if c >= FEqual {
		c = [...]Condition{Equal, NotEqual, Minus, BelowEqual, Greater, GreaterEqual}[c-FEqual]
	}
	return uint32(c)
}

func (a *AArch64) Product(x, y Register) {
	a.Int(Mul, Scratch, x, y)
	a.Int(HighProduct, Extra, x, y)
}

func (a *AArch64) Divide(signed bool, x, y Register, remainder bool) {
	op := UnsignedDivide
	if signed {
		op = SignedDivide
	}
	a.Int(op, Scratch, x, y)
	if remainder {
		a.Remainder(Extra, x, Scratch, y)
	}
}

func (a *AArch64) Jump(l *Label)                    { a.branch(0x14000000, l, 26, 0) }
func (a *AArch64) When(c Condition, l *Label)       { a.branch(0x54000000|c.armCode(), l, 19, 5) }
func (a *AArch64) WhenZero(r Register, l *Label)    { a.branch(0xb4000000|reg(r), l, 19, 5) }
func (a *AArch64) WhenNonzero(r Register, l *Label) { a.branch(0xb5000000|reg(r), l, 19, 5) }
func (a *AArch64) Return()                          { a.emit(0xd65f03c0) }
func (a *AArch64) Flag(d Register, c Condition)     { a.emit(0x9a9f07e0 | (c.armCode()^1)<<12 | reg(d)) }
func (a *AArch64) Compare(x, y Register)            { a.emit(0xeb000000 | three(Zero, x, y)) }
func (a *AArch64) CompareSign(high, low Register)   { a.emit(0xeb80fc00 | three(Zero, high, low)) }
func (a *AArch64) PackCounter()                     { a.emit(0xaa008000 | three(Frame, Frame, Counter)) }
func (a *AArch64) Tick()                            { a.emit(0xf1000508) }

func slotIndex(slot int) uint32 {
	if slot < 0 || slot >= 4096 {
		panic("AArch64 frame offset out of range")
	}
	return uint32(slot) << 10
}
func (a *AArch64) Load(r Register, slot int)  { a.emit(0xf9400000 | slotIndex(slot) | reg(r)) }
func (a *AArch64) Store(r Register, slot int) { a.emit(0xf9000000 | slotIndex(slot) | reg(r)) }
func (a *AArch64) Move(d, x Register) {
	if d != x {
		a.emit(0xaa0003e0 | reg(x)<<16 | reg(d))
	}
}
func (a *AArch64) Constant(d Register, n uint64) {
	a.emit(0xd2800000 | uint32(n&65535)<<5 | reg(d))
	for j := 1; j < 4; j++ {
		if v := uint32(n >> (16 * j) & 65535); v != 0 {
			a.emit(0xf2800000 | uint32(j)<<21 | v<<5 | reg(d))
		}
	}
}

func (a *AArch64) Begin() {}
func (a *AArch64) Int(op IntegerOp, d, x, y Register) {
	base := [...]uint32{
		Add: 0x8b000000, Sub: 0xcb000000, Mul: 0x9b007c00, And: 0x8a000000, Or: 0xaa000000, Xor: 0xca000000,
		Adds: 0xab000000, Subs: 0xeb000000, HighProduct: 0x9b407c00, SignedDivide: 0x9ac00c00, UnsignedDivide: 0x9ac00800,
	}
	a.emit(base[op] | three(d, x, y))
}
func (a *AArch64) Remainder(d, x, q, y Register) { a.emit(0x9b008000 | three(d, q, y) | reg(x)<<10) }
func (a *AArch64) Extend(d, x Register, width int, signed bool) {
	if width == 64 {
		a.Move(d, x)
		return
	}
	if width != 32 && width != 16 && width != 8 {
		panic("unsupported integer width")
	}
	base := uint32(0xd3400000)
	if signed {
		base = 0x93400000
	}
	a.emit(base | uint32(width-1)<<10 | reg(x)<<5 | reg(d))
}

func (w Precision) armBits() uint32 {
	if w == Double {
		return 0x400000
	}
	return 0
}
func (w Precision) transferBits() uint32 {
	if w == Double {
		return 0x80400000
	}
	return 0
}
func (a *AArch64) FloatInput(w Precision, fp uint32, x Register) {
	a.emit(0x1e270000 | w.transferBits() | reg(x)<<5 | fp)
}
func (a *AArch64) FloatResult(w Precision, d Register) {
	a.emit(0x1e260000 | w.transferBits() | reg(d))
}
func (a *AArch64) Float(w Precision, op FloatOp) {
	base := [...]uint32{FAdd: 0x1e202800, FSub: 0x1e203800, FMul: 0x1e200800, FDiv: 0x1e201800}
	a.emit(w.armBits() | base[op] | 1<<16)
}
func (a *AArch64) FloatCompare(w Precision) { a.emit(0x1e212000 | w.armBits()) }
func (a *AArch64) IntToFloat(w Precision, fp uint32, r Register, signed bool) {
	base := uint32(0x9e220000)
	if !signed {
		base = 0x9e230000
	}
	a.emit(base | w.armBits() | reg(r)<<5 | fp)
}
func (a *AArch64) FloatConvert(w Precision) {
	if w == Double {
		a.emit(0x1e22c000)
	} else {
		a.emit(0x1e624000)
	}
}
func (a *AArch64) FloatNegate(w Precision, d, r Register) {
	base := uint32(0x52010000)
	if w == Double {
		base = 0xd2410000
	}
	a.emit(base | reg(r)<<5 | reg(d))
}

func (a *AArch64) Indexed(load bool, width int, data, base, index Register) {
	size := uint32(sizeCode(width))
	word := uint32(0x38206800) | size<<30 | three(data, base, index)
	if load {
		word |= 1 << 22
	}
	if width > 1 {
		word |= 1 << 12
	}
	a.emit(word)
}

func (a *AArch64) Field(load bool, width int, data, base Register, offset int) {
	size := uint32(fieldSize(width, offset))
	word := uint32(0x39000000) | size<<30 | uint32(offset/width)<<10 | reg(base)<<5 | reg(data)
	if load {
		word |= 1 << 22
	}
	a.emit(word)
}
