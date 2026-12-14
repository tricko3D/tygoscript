package arm64

import (
	"encoding/binary"
	"fmt"
)

type Register uint32

const (
	Frame   Register = 0
	LHS     Register = 1
	RHS     Register = 2
	Counter Register = 8
	Scratch Register = 16
	Extra   Register = 17
	Zero    Register = 31
)

func reg(r Register) uint32 {
	if r > Extra && r != Zero {
		panic("register outside leaf ABI")
	}
	return uint32(r)
}
func three(d, x, y Register) uint32 { return reg(d) | reg(x)<<5 | reg(y)<<16 }

type Label struct {
	bound  bool
	offset int
}
type relocation struct {
	at           int
	target       *Label
	width, shift int
}
type Assembler struct {
	words  []uint32
	fixups []relocation
}

func (a *Assembler) Offset() int { return 4 * len(a.words) }
func (a *Assembler) Bind(l *Label) {
	if l.bound {
		panic("duplicate AArch64 label")
	}
	l.bound = true
	l.offset = len(a.words)
}
func (a *Assembler) emit(w uint32) { a.words = append(a.words, w) }
func (a *Assembler) branch(base uint32, l *Label, width, shift int) {
	a.fixups = append(a.fixups, relocation{len(a.words), l, width, shift})
	a.emit(base)
}
func (a *Assembler) Bytes() []byte {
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

type Condition uint32

const (
	Equal        Condition = 0
	NotEqual     Condition = 1
	Carry        Condition = 2
	Below        Condition = 3
	Minus        Condition = 4
	Overflow     Condition = 6
	Above        Condition = 8
	BelowEqual   Condition = 9
	GreaterEqual Condition = 10
	Less         Condition = 11
	Greater      Condition = 12
	LessEqual    Condition = 13
)

func (a *Assembler) Jump(l *Label)                    { a.branch(0x14000000, l, 26, 0) }
func (a *Assembler) When(c Condition, l *Label)       { a.branch(0x54000000|uint32(c), l, 19, 5) }
func (a *Assembler) WhenZero(r Register, l *Label)    { a.branch(0xb4000000|reg(r), l, 19, 5) }
func (a *Assembler) WhenNonzero(r Register, l *Label) { a.branch(0xb5000000|reg(r), l, 19, 5) }
func (a *Assembler) Return()                          { a.emit(0xd65f03c0) }
func (a *Assembler) Flag(d Register, c Condition)     { a.emit(0x9a9f07e0 | uint32(c^1)<<12 | reg(d)) }
func (a *Assembler) Compare(x, y Register)            { a.emit(0xeb000000 | three(Zero, x, y)) }
func (a *Assembler) CompareSign(high, low Register)   { a.emit(0xeb80fc00 | three(Zero, high, low)) }
func (a *Assembler) PackCounter()                     { a.emit(0xaa008000 | three(Frame, Frame, Counter)) }
func (a *Assembler) Tick()                            { a.emit(0xf1000508) }

func slotIndex(slot int) uint32 {
	if slot < 0 || slot >= 4096 {
		panic("AArch64 frame offset out of range")
	}
	return uint32(slot) << 10
}
func (a *Assembler) Load(r Register, slot int)  { a.emit(0xf9400000 | slotIndex(slot) | reg(r)) }
func (a *Assembler) Store(r Register, slot int) { a.emit(0xf9000000 | slotIndex(slot) | reg(r)) }
func (a *Assembler) Move(d, x Register) {
	if d != x {
		a.emit(0xaa0003e0 | reg(x)<<16 | reg(d))
	}
}
func (a *Assembler) Constant(d Register, n uint64) {
	a.emit(0xd2800000 | uint32(n&65535)<<5 | reg(d))
	for j := 1; j < 4; j++ {
		if v := uint32(n >> (16 * j) & 65535); v != 0 {
			a.emit(0xf2800000 | uint32(j)<<21 | v<<5 | reg(d))
		}
	}
}

type IntegerOp uint32

const (
	Add            IntegerOp = 0x8b000000
	Sub            IntegerOp = 0xcb000000
	Mul            IntegerOp = 0x9b007c00
	And            IntegerOp = 0x8a000000
	Or             IntegerOp = 0xaa000000
	Xor            IntegerOp = 0xca000000
	Adds           IntegerOp = 0xab000000
	Subs           IntegerOp = 0xeb000000
	HighProduct    IntegerOp = 0x9b407c00
	SignedDivide   IntegerOp = 0x9ac00c00
	UnsignedDivide IntegerOp = 0x9ac00800
)

func (a *Assembler) Int(op IntegerOp, d, x, y Register) { a.emit(uint32(op) | three(d, x, y)) }
func (a *Assembler) Remainder(d, x, q, y Register)      { a.emit(0x9b008000 | three(d, q, y) | reg(x)<<10) }
func (a *Assembler) Extend(d, x Register, width int, signed bool) {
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

type FloatOp uint32

const (
	FAdd FloatOp = 0x1e202800
	FSub FloatOp = 0x1e203800
	FMul FloatOp = 0x1e200800
	FDiv FloatOp = 0x1e201800
)

type Precision uint32

const (
	Single Precision = 0
	Double Precision = 0x400000
)

func (w Precision) transferBits() uint32 {
	if w == Double {
		return 0x80400000
	}
	return 0
}
func (a *Assembler) FloatInput(w Precision, fp uint32, x Register) {
	a.emit(0x1e270000 | w.transferBits() | reg(x)<<5 | fp)
}
func (a *Assembler) FloatResult(w Precision, d Register) {
	a.emit(0x1e260000 | w.transferBits() | reg(d))
}
func (a *Assembler) Float(w Precision, op FloatOp) { a.emit(uint32(w) | uint32(op) | 1<<16) }
func (a *Assembler) FloatCompare(w Precision)      { a.emit(0x1e212000 | uint32(w)) }
func (a *Assembler) IntToFloat(w Precision, fp uint32, r Register, signed bool) {
	base := uint32(0x9e220000)
	if !signed {
		base = 0x9e230000
	}
	a.emit(base | uint32(w) | reg(r)<<5 | fp)
}
func (a *Assembler) FloatConvert(w Precision) {
	if w == Double {
		a.emit(0x1e22c000)
	} else {
		a.emit(0x1e624000)
	}
}
func (a *Assembler) FloatNegate(w Precision, d, r Register) {
	base := uint32(0x52010000)
	if w == Double {
		base = 0xd2410000
	}
	a.emit(base | reg(r)<<5 | reg(d))
}
