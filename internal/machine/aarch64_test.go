package machine

import (
	"bytes"
	"debug/macho"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAssemblyMatchesClang(t *testing.T) {
	var a AArch64
	var entry Label
	a.Bind(&entry)
	a.Constant(8, 65535)
	a.Move(12, 15)
	a.Int(Add, 3, 4, 5)
	a.Int(Adds, 3, 4, 5)
	a.Int(Sub, 3, 4, 5)
	a.Int(Subs, 3, 4, 5)
	a.Int(Sub, 3, Zero, 4)
	a.Tick()
	a.PackCounter()
	a.Compare(4, 5)
	a.Flag(3, Equal)
	a.Flag(3, NotEqual)
	a.Flag(3, Minus)
	a.Flag(3, Greater)
	a.Int(Mul, 3, 4, 5)
	a.Int(HighProduct, 3, 4, 5)
	a.CompareSign(3, 4)
	a.Int(SignedDivide, 3, 4, 5)
	a.Int(UnsignedDivide, 3, 4, 5)
	a.Remainder(3, 6, 4, 5)
	a.FloatNegate(Double, 3, 4)
	a.FloatNegate(Single, 3, 4)
	for _, signed := range []bool{true, false} {
		for _, w := range []int{8, 16, 32} {
			a.Extend(3, 4, w, signed)
		}
	}
	a.Load(3, 1)
	a.Store(3, 1)
	for _, p := range []Precision{Single, Double} {
		a.FloatInput(p, 0, 4)
		a.FloatInput(p, 1, 5)
		a.FloatResult(p, 3)
	}
	for _, op := range []FloatOp{FAdd, FSub, FMul, FDiv} {
		a.Float(Single, op)
	}
	a.FloatCompare(Single)
	a.FloatCompare(Double)
	a.IntToFloat(Double, 0, 4, true)
	a.IntToFloat(Single, 0, 4, true)
	a.IntToFloat(Double, 0, 4, false)
	a.FloatConvert(Double)
	a.FloatConvert(Single)
	for _, size := range []int{1, 2, 4, 8} {
		a.Indexed(true, size, 16, 14, 9)
		a.Indexed(false, size, 16, 14, 9)
	}
	for _, w := range []int{1, 2, 4, 8} {
		a.Field(true, w, Scratch, Extra, w*2)
		a.Field(false, w, LHS, Extra, w*2)
	}
	a.Field(false, 8, 7, Extra, 128)
	a.Field(true, 4, 9, Extra, 0)
	a.WhenNonzero(3, &entry)
	a.WhenZero(3, &entry)
	a.When(Equal, &entry)
	a.When(Overflow, &entry)
	a.When(NotEqual, &entry)
	a.Jump(&entry)
	a.Return()
	src := `
.text
_entry:
mov x8,#0xffff
mov x12,x15
add x3,x4,x5
adds x3,x4,x5
sub x3,x4,x5
subs x3,x4,x5
neg x3,x4
subs x8,x8,#1
orr x0,x0,x8,lsl #32
cmp x4,x5
cset x3,eq
cset x3,ne
cset x3,mi
cset x3,gt
mul x3,x4,x5
smulh x3,x4,x5
cmp x3,x4,asr #63
sdiv x3,x4,x5
udiv x3,x4,x5
msub x3,x4,x5,x6
eor x3,x4,#0x8000000000000000
eor w3,w4,#0x80000000
sxtb x3,w4
sxth x3,w4
sxtw x3,w4
ubfx x3,x4,#0,#8
ubfx x3,x4,#0,#16
ubfx x3,x4,#0,#32
ldr x3, [x0,#8]
str x3, [x0,#8]
fmov s0,w4
fmov s1,w5
fmov w3,s0
fmov d0,x4
fmov d1,x5
fmov x3,d0
fadd s0,s0,s1
fsub s0,s0,s1
fmul s0,s0,s1
fdiv s0,s0,s1
fcmp s0,s1
fcmp d0,d1
scvtf d0,x4
scvtf s0,x4
ucvtf d0,x4
fcvt d0,s0
fcvt s0,d0
ldrb w16,[x14,x9]
strb w16,[x14,x9]
ldrh w16,[x14,x9,lsl #1]
strh w16,[x14,x9,lsl #1]
ldr w16,[x14,x9,lsl #2]
str w16,[x14,x9,lsl #2]
ldr x16,[x14,x9,lsl #3]
str x16,[x14,x9,lsl #3]
ldrb w16,[x17,#2]
strb w1,[x17,#2]
ldrh w16,[x17,#4]
strh w1,[x17,#4]
ldr w16,[x17,#8]
str w1,[x17,#8]
ldr x16,[x17,#16]
str x1,[x17,#16]
str x7,[x17,#128]
ldr w9,[x17]
cbnz x3, _entry
cbz x3, _entry
b.eq _entry
b.vs _entry
b.ne _entry
b _entry
ret
`
	checkAssembly(t, "arm64", src, a.Bytes())
}
func checkAssembly(t *testing.T, arch, src string, actual []byte) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "check.o")
	cmd := exec.Command("clang", "-arch", arch, "-c", "-x", "assembler", "-", "-o", path)
	cmd.Stdin = strings.NewReader(src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	f, err := macho.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	want, err := f.Section("__text").Data()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, actual) {
		t.Fatalf("clang %x\nemit  %x", want, actual)
	}
}
func TestInvalidAssembly(t *testing.T) {
	for _, check := range []func(*AArch64){
		func(a *AArch64) { a.Load(0, 4096) },
		func(a *AArch64) { a.Store(0, -1) },
		func(a *AArch64) { a.Move(0, 18) },
		func(a *AArch64) { a.Indexed(true, 3, 1, 2, 3) },
		func(a *AArch64) { a.Jump(&Label{}); a.Bytes() },
		func(a *AArch64) { var l Label; a.Bind(&l); a.Bind(&l) },
		func(a *AArch64) {
			var l Label
			a.Bind(&l)
			a.words = make([]uint32, 1<<18+1)
			a.When(Equal, &l)
			a.Bytes()
		},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted invalid assembly")
				}
			}()
			check(&AArch64{})
		}()
	}
}
