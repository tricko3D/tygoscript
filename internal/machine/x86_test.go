package machine

import "testing"

func TestX86AssemblyMatchesClang(t *testing.T) {
	var a X86
	var entry Label
	a.Bind(&entry)
	a.Begin()
	a.Constant(4, 65535)
	a.Constant(7, 0xfedcba9876543210)
	a.Move(9, 14)
	a.Int(Add, 3, 3, 4)
	a.Int(Subs, 4, 3, 4)
	a.Int(Sub, 6, Zero, LHS)
	a.Int(Mul, 7, 9, 7)
	a.Int(And, 3, 3, 6)
	a.Int(Or, 4, 4, 9)
	a.Int(Xor, 6, 6, 14)
	a.Product(4, RHS)
	a.CompareSign(Extra, Scratch)
	a.Divide(false, LHS, RHS, true)
	a.Tick()
	a.PackCounter()
	a.Compare(4, 3)
	a.Flag(7, Equal)
	a.Flag(4, Greater)
	a.Flag(3, Below)
	a.Extend(9, LHS, 8, true)
	a.Extend(4, 7, 16, true)
	a.Extend(6, 14, 32, true)
	a.Extend(7, LHS, 8, false)
	a.Extend(3, 14, 16, false)
	a.Load(6, 0)
	a.Load(9, 1)
	a.Store(4, 4095)
	a.Store(Zero, 16)
	for _, width := range []int{1, 2, 4, 8} {
		a.Indexed(true, width, Scratch, 14, 7)
		a.Indexed(false, width, LHS, 14, 7)
	}
	for _, p := range []Precision{Single, Double} {
		a.FloatInput(p, 0, 4)
		a.FloatInput(p, 1, 6)
		a.FloatResult(p, 9)
		a.FloatNegate(p, 7, 7)
		a.IntToFloat(p, 1, 4, true)
	}
	for _, op := range []FloatOp{FAdd, FSub, FMul, FDiv} {
		a.Float(Single, op)
	}
	a.FloatCompare(Single)
	a.Flag(3, FEqual)
	a.FloatCompare(Double)
	a.Flag(7, FNotEqual)
	a.FloatConvert(Double)
	a.FloatConvert(Single)
	for _, w := range []int{1, 2, 4, 8} {
		a.Field(true, w, Scratch, Extra, w*2)
		a.Field(false, w, LHS, Extra, w*2)
	}
	a.Field(false, 8, 7, Extra, 128)
	a.Field(true, 4, 9, Extra, 0)
	a.WhenNonzero(4, &entry)
	a.WhenZero(7, &entry)
	a.When(Equal, &entry)
	a.When(Overflow, &entry)
	a.When(BelowEqual, &entry)
	a.Jump(&entry)
	a.Return()
	checkAssembly(t, "x86_64", `
.text
_entry:
pushq %rbx
pushq %r12
pushq %r13
pushq %r14
pushq %r15
movl $65535,%r9d
movabsq $0xfedcba9876543210,%r12
movq %r14,%r13
addq %r9,%rcx
movq %r9,%r10
movq %rcx,%r9
subq %r10,%r9
movq %rsi,%rbx
negq %rbx
imulq %r13,%r12
andq %rbx,%rcx
orq %r13,%r9
xorq %r14,%rbx
movq %r9,%rax
imulq %rdx
movq %rdx,%r11
movq %rax,%r10
sarq $63,%r10
cmpq %r10,%r11
movq %rdx,%r10
movq %rsi,%rax
xorl %edx,%edx
divq %r10
movq %rdx,%r11
movq %r10,%rdx
decq %r8
movq %r8,%rax
shlq $32,%rax
orq %rdi,%rax
cmpq %rcx,%r9
sete %r12b
movzbl %r12b,%r12d
setg %r9b
movzbl %r9b,%r9d
setb %cl
movzbl %cl,%ecx
movsbq %sil,%r13
movswq %r12w,%r9
movslq %r14d,%rbx
movzbl %sil,%r12d
movzwl %r14w,%ecx
movq (%rdi),%rbx
movq 8(%rdi),%r13
movq %r9,32760(%rdi)
movq $0,128(%rdi)
movzbl (%r14,%r12,1),%eax
movb %sil,(%r14,%r12,1)
movzwl (%r14,%r12,2),%eax
movw %si,(%r14,%r12,2)
movl (%r14,%r12,4),%eax
movl %esi,(%r14,%r12,4)
movq (%r14,%r12,8),%rax
movq %rsi,(%r14,%r12,8)
movd %r9d,%xmm0
movd %ebx,%xmm1
movd %xmm0,%r13d
btcl $31,%r12d
cvtsi2ssq %r9,%xmm1
movq %r9,%xmm0
movq %rbx,%xmm1
movq %xmm0,%r13
btcq $63,%r12
cvtsi2sdq %r9,%xmm1
addss %xmm1,%xmm0
subss %xmm1,%xmm0
mulss %xmm1,%xmm0
divss %xmm1,%xmm0
ucomiss %xmm1,%xmm0
sete %cl
setnp %r10b
andb %r10b,%cl
movzbl %cl,%ecx
ucomisd %xmm1,%xmm0
setne %r12b
setp %r10b
orb %r10b,%r12b
movzbl %r12b,%r12d
cvtss2sd %xmm0,%xmm0
cvtsd2ss %xmm0,%xmm0
movzbl 2(%r11),%eax
movb %sil,2(%r11)
movzwl 4(%r11),%eax
movw %si,4(%r11)
movl 8(%r11),%eax
movl %esi,8(%r11)
movq 16(%r11),%rax
movq %rsi,16(%r11)
movq %r12,128(%r11)
movl (%r11),%r13d
testq %r9,%r9
jne _entry
testq %r12,%r12
je _entry
je _entry
jo _entry
jbe _entry
jmp _entry
popq %r15
popq %r14
popq %r13
popq %r12
popq %rbx
ret
`, a.Bytes())
}

func TestInvalidX86Assembly(t *testing.T) {
	for _, check := range []func(*X86){
		func(a *X86) { a.Load(0, 4096) },
		func(a *X86) { a.Store(0, -1) },
		func(a *X86) { a.Move(0, 5) },
		func(a *X86) { a.Indexed(true, 3, 1, 14, 3) },
		func(a *X86) { a.Indexed(true, 4, 1, 9, 3) },
		func(a *X86) { a.Jump(&Label{}); a.Bytes() },
		func(a *X86) { var l Label; a.Jump(&l); a.Bind(&l); a.Bytes() },
		func(a *X86) { var l Label; a.Bind(&l); a.Bind(&l) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("accepted invalid x86-64 assembly")
				}
			}()
			check(&X86{})
		}()
	}
}
