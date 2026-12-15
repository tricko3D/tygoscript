package machine

import (
	"encoding/binary"
	"fmt"
	"math"
)

type xreg byte

const (
	rax xreg = iota
	rcx
	rdx
	rbx
	rsp
	rbp
	rsi
	rdi
	r8
	r9
	r10
	r11
	r12
	r13
	r14
	r15
)

func phys(r Register) xreg {
	switch r {
	case Frame:
		return rdi
	case LHS:
		return rsi
	case RHS:
		return rdx
	case 3:
		return rcx
	case 4:
		return r9
	case 6:
		return rbx
	case 7:
		return r12
	case Counter:
		return r8
	case 9:
		return r13
	case 14:
		return r14
	case 15:
		return r15
	case Scratch:
		return rax
	case Extra:
		return r11
	default:
		panic("register outside x86-64 leaf ABI")
	}
}

type x86Fixup struct {
	at     int
	target *Label
}

type X86 struct {
	code   []byte
	fixups []x86Fixup
}

func (a *X86) Offset() int     { return len(a.code) }
func (a *X86) emit(bs ...byte) { a.code = append(a.code, bs...) }
func (a *X86) word(n uint32)   { a.code = binary.LittleEndian.AppendUint32(a.code, n) }
func (a *X86) Bind(l *Label) {
	if l.bound {
		panic("duplicate x86-64 label")
	}
	l.bound = true
	l.offset = a.Offset()
}
func (a *X86) relative(l *Label) {
	a.fixups = append(a.fixups, x86Fixup{a.Offset(), l})
	a.word(0)
}
func (a *X86) Bytes() []byte {
	for _, f := range a.fixups {
		if !f.target.bound || f.target.offset >= len(a.code) {
			panic(fmt.Sprintf("unresolved x86-64 target at %d", f.at))
		}
		displacement := f.target.offset - (f.at + 4)
		if displacement < math.MinInt32 || displacement > math.MaxInt32 {
			panic("x86-64 branch out of range")
		}
		binary.LittleEndian.PutUint32(a.code[f.at:], uint32(displacement))
	}
	return a.code
}
func (a *X86) Jump(l *Label)            { a.emit(0xe9); a.relative(l) }
func (a *X86) jumpIf(cc byte, l *Label) { a.emit(0x0f, 0x80|cc); a.relative(l) }

func (a *X86) rex(wide bool, reg, index, base xreg, force bool) {
	prefix := byte(0x40 | (reg>>3)<<2 | (index>>3)<<1 | base>>3)
	if wide {
		prefix |= 8
	}
	if prefix != 0x40 || force {
		a.emit(prefix)
	}
}
func modrm(reg, rm xreg) byte { return byte(0xc0 | (reg&7)<<3 | rm&7) }
func (a *X86) binary(op byte, dst, src xreg) {
	a.rex(true, src, 0, dst, false)
	a.emit(op, modrm(src, dst))
}
func (a *X86) move(dst, src xreg) {
	if dst != src {
		a.binary(0x89, dst, src)
	}
}
func (a *X86) Move(d, x Register) { a.move(phys(d), phys(x)) }
func (a *X86) Constant(d Register, n uint64) {
	r := phys(d)
	wide := n > math.MaxUint32
	a.rex(wide, 0, 0, r, false)
	a.emit(0xb8 | byte(r&7))
	if wide {
		a.code = binary.LittleEndian.AppendUint64(a.code, n)
	} else {
		a.word(uint32(n))
	}
}
func (a *X86) frame(op byte, r xreg, slot int) {
	if slot < 0 || slot >= 4096 {
		panic("x86-64 frame offset out of range")
	}
	a.rex(true, r, 0, rdi, false)
	addr := byte((r&7)<<3 | rdi)
	switch {
	case slot == 0:
		a.emit(op, addr)
	case slot < 16:
		a.emit(op, 0x40|addr, byte(slot*8))
	default:
		a.emit(op, 0x80|addr)
		a.word(uint32(slot * 8))
	}
}
func (a *X86) Load(r Register, slot int) { a.frame(0x8b, phys(r), slot) }
func (a *X86) Store(r Register, slot int) {
	if r == Zero {
		a.frame(0xc7, 0, slot)
		a.word(0)
		return
	}
	a.frame(0x89, phys(r), slot)
}
func (a *X86) memoryOp(load bool, width int, d, i, b xreg) {
	if width == 2 && !load {
		a.emit(0x66)
	}
	a.rex(width == 8, d, i, b, !load && width == 1 && d >= rsp)
	switch {
	case load && width == 1:
		a.emit(0x0f, 0xb6)
	case load && width == 2:
		a.emit(0x0f, 0xb7)
	case load:
		a.emit(0x8b)
	case width == 1:
		a.emit(0x88)
	default:
		a.emit(0x89)
	}
}

func (a *X86) Indexed(load bool, width int, data, base, index Register) {
	d, b, i := phys(data), phys(base), phys(index)
	if b&7 == rbp || i == rsp {
		panic("invalid x86-64 indexed address")
	}
	scale := sizeCode(width)
	a.memoryOp(load, width, d, i, b)
	a.emit(byte((d&7)<<3)|4, scale<<6|byte((i&7)<<3|b&7))
}

func (a *X86) Field(load bool, width int, data, base Register, offset int) {
	fieldSize(width, offset)
	d, b := phys(data), phys(base)
	if b&7 == rsp {
		panic("invalid x86-64 field address")
	}
	a.memoryOp(load, width, d, 0, b)
	addr := byte((d&7)<<3 | b&7)
	switch {
	case offset == 0 && b&7 != rbp:
		a.emit(addr)
	case offset < 128:
		a.emit(0x40|addr, byte(offset))
	default:
		a.emit(0x80 | addr)
		a.word(uint32(offset))
	}

}

func (a *X86) Begin() {
	a.emit(0x53, 0x41, 0x54, 0x41, 0x55, 0x41, 0x56, 0x41, 0x57)
}
func (a *X86) Return() {
	a.emit(0x41, 0x5f, 0x41, 0x5e, 0x41, 0x5d, 0x41, 0x5c, 0x5b, 0xc3)
}
func (a *X86) PackCounter() {
	a.move(rax, r8)
	a.emit(0x48, 0xc1, 0xe0, 32)
	a.binary(0x09, rax, rdi)
}
func (a *X86) Tick() { a.emit(0x49, 0xff, 0xc8) }

func (c Condition) x86Code() byte {
	switch c {
	case Equal, FEqual:
		return 4
	case NotEqual, FNotEqual:
		return 5
	case Carry, FGreaterEqual:
		return 3
	case Below, FLess:
		return 2
	case Minus:
		return 8
	case Overflow:
		return 0
	case Above, FGreater:
		return 7
	case BelowEqual, FLessEqual:
		return 6
	case GreaterEqual:
		return 13
	case Less:
		return 12
	case Greater:
		return 15
	case LessEqual:
		return 14
	default:
		panic("invalid x86-64 condition")
	}
}
func (a *X86) When(c Condition, l *Label) {
	switch c {
	case FEqual, FLess, FLessEqual:
		var unordered Label
		a.jumpIf(10, &unordered)
		a.jumpIf(c.x86Code(), l)
		a.Bind(&unordered)
		return
	case FNotEqual:
		a.jumpIf(10, l)
	}
	a.jumpIf(c.x86Code(), l)
}
func (a *X86) WhenZero(r Register, l *Label) {
	a.binary(0x85, phys(r), phys(r))
	a.When(Equal, l)
}
func (a *X86) WhenNonzero(r Register, l *Label) {
	a.binary(0x85, phys(r), phys(r))
	a.When(NotEqual, l)
}
func (a *X86) set(r xreg, cc byte) {
	a.rex(false, 0, 0, r, r >= rsp)
	a.emit(0x0f, 0x90|cc, modrm(0, r))
}
func (a *X86) Flag(d Register, c Condition) {
	r := phys(d)
	a.set(r, c.x86Code())
	switch c {
	case FEqual, FLess, FLessEqual, FNotEqual:
		op, parity := byte(0x20), byte(11)
		if c == FNotEqual {
			op, parity = 0x08, 10
		}
		a.set(r10, parity)
		a.rex(false, r10, 0, r, false)
		a.emit(op, modrm(r10, r))
	}
	a.Extend(d, d, 8, false)
}
func (a *X86) Compare(x, y Register) { a.binary(0x39, phys(x), phys(y)) }
func (a *X86) CompareSign(high, low Register) {
	a.move(r10, phys(low))
	a.emit(0x49, 0xc1, 0xfa, 63)
	a.binary(0x39, phys(high), r10)
}

func (a *X86) Extend(d, x Register, width int, signed bool) {
	dst, src := phys(d), phys(x)
	switch width {
	case 64:
		a.move(dst, src)
	case 32:
		a.rex(signed, dst, 0, src, false)
		if signed {
			a.emit(0x63)
		} else {
			a.emit(0x8b)
		}
		a.emit(modrm(dst, src))
	case 8, 16:
		op := byte(0xb6)
		if signed {
			op += 8
		}
		if width == 16 {
			op++
		}
		a.rex(signed, dst, 0, src, width == 8 && src >= rsp)
		a.emit(0x0f, op, modrm(dst, src))
	default:
		panic("unsupported integer width")
	}
}

func (a *X86) Int(op IntegerOp, d, x, y Register) {
	dst, rhs := phys(d), phys(y)
	if x == Zero && op == Sub {
		a.move(dst, rhs)
		a.rex(true, 0, 0, dst, false)
		a.emit(0xf7, modrm(3, dst))
		return
	}
	lhs := phys(x)
	if dst == rhs && dst != lhs {
		if op == Sub || op == Subs {
			a.move(r10, rhs)
			rhs = r10
		} else {
			lhs, rhs = rhs, lhs
		}
	}
	a.move(dst, lhs)
	if op == Mul {
		a.rex(true, dst, 0, rhs, false)
		a.emit(0x0f, 0xaf, modrm(dst, rhs))
		return
	}
	base := [...]byte{Add: 0x01, Adds: 0x01, Sub: 0x29, Subs: 0x29, And: 0x21, Or: 0x09, Xor: 0x31}
	a.binary(base[op], dst, rhs)
}
func (a *X86) Product(x, y Register) {
	a.move(rax, phys(x))
	r := phys(y)
	a.rex(true, 0, 0, r, false)
	a.emit(0xf7, modrm(5, r))
	a.move(r11, rdx)
}
func (a *X86) Divide(signed bool, x, y Register, remainder bool) {
	a.move(r10, phys(y))
	a.move(rax, phys(x))
	if signed {
		var normal, done Label
		a.emit(0x49, 0x83, 0xfa, 0xff)
		a.When(NotEqual, &normal)
		a.emit(0x48, 0xf7, 0xd8, 0x31, 0xd2)
		a.Jump(&done)
		a.Bind(&normal)
		a.emit(0x48, 0x99, 0x49, 0xf7, 0xfa)
		a.Bind(&done)
	} else {
		a.emit(0x31, 0xd2, 0x49, 0xf7, 0xf2)
	}
	if remainder {
		a.move(r11, rdx)
	}
	if y == RHS {
		a.move(rdx, r10)
	}
}

func (w Precision) scalarPrefix() byte {
	if w == Double {
		return 0xf2
	}
	return 0xf3
}
func (a *X86) FloatInput(w Precision, fp uint32, x Register) {
	r := phys(x)
	a.emit(0x66)
	a.rex(w == Double, xreg(fp), 0, r, false)
	a.emit(0x0f, 0x6e, modrm(xreg(fp), r))
}
func (a *X86) FloatResult(w Precision, d Register) {
	r := phys(d)
	a.emit(0x66)
	a.rex(w == Double, 0, 0, r, false)
	a.emit(0x0f, 0x7e, modrm(0, r))
}
func (a *X86) Float(w Precision, op FloatOp) {
	base := [...]byte{FAdd: 0x58, FSub: 0x5c, FMul: 0x59, FDiv: 0x5e}
	a.emit(w.scalarPrefix(), 0x0f, base[op], 0xc1)
}
func (a *X86) FloatCompare(w Precision) {
	if w == Double {
		a.emit(0x66)
	}
	a.emit(0x0f, 0x2e, 0xc1)
}
func (a *X86) FloatConvert(w Precision) {
	if w == Double {
		a.emit(0xf3)
	} else {
		a.emit(0xf2)
	}
	a.emit(0x0f, 0x5a, 0xc0)
}
func (a *X86) FloatNegate(w Precision, d, x Register) {
	r := phys(d)
	a.move(r, phys(x))
	a.rex(w == Double, 0, 0, r, false)
	sign := byte(31)
	if w == Double {
		sign = 63
	}
	a.emit(0x0f, 0xba, modrm(7, r), sign)
}
func (a *X86) signedFloat(w Precision, fp, r xreg) {
	a.emit(w.scalarPrefix())
	a.rex(true, fp, 0, r, false)
	a.emit(0x0f, 0x2a, modrm(fp, r))
}
func (a *X86) IntToFloat(w Precision, fp uint32, x Register, signed bool) {
	r, target := phys(x), xreg(fp)
	if signed {
		a.signedFloat(w, target, r)
		return
	}
	var small, rounded, done Label
	a.binary(0x85, r, r)
	a.jumpIf(9, &small)
	a.move(r10, r)
	a.emit(0x49, 0xd1, 0xea)
	a.When(Carry, &rounded)
	a.emit(0x49, 0x83, 0xca, 0x01)
	a.Bind(&rounded)
	a.signedFloat(w, target, r10)
	a.emit(w.scalarPrefix(), 0x0f, 0x58, modrm(target, target))
	a.Jump(&done)
	a.Bind(&small)
	a.signedFloat(w, target, r)
	a.Bind(&done)
}
