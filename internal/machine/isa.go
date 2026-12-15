package machine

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

type Label struct {
	bound  bool
	offset int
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

type IntegerOp uint8

const (
	Add IntegerOp = iota
	Sub
	Mul
	And
	Or
	Xor
	Adds
	Subs
	HighProduct
	SignedDivide
	UnsignedDivide
)

type FloatOp uint8

const (
	FAdd FloatOp = iota
	FSub
	FMul
	FDiv
)

type Precision uint8

const (
	Single Precision = iota
	Double
)

const (
	FEqual Condition = iota + 16
	FNotEqual
	FLess
	FLessEqual
	FGreater
	FGreaterEqual
)

func sizeCode(width int) byte {
	switch width {
	case 1:
		return 0
	case 2:
		return 1
	case 4:
		return 2
	case 8:
		return 3
	default:
		panic("invalid memory access width")
	}
}

func fieldSize(width, offset int) byte {
	code := sizeCode(width)
	if offset < 0 || offset%width != 0 || offset/width >= 4096 {
		panic("field offset out of range")
	}
	return code
}
