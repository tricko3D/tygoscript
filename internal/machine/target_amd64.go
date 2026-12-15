package machine

type Assembler = X86

const (
	Alignment    = 1
	Features     = "x86-64+sse2"
	BundleHeader = "TYGOX64\x01"
)

func Registers() []Register { return []Register{3, 4, 6, 7, 9, 14, 15} }
