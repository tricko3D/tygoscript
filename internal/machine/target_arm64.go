package machine

type Assembler = AArch64

const (
	Alignment    = 4
	Features     = "armv8-a+fp"
	BundleHeader = "TYGOA64\x01"
)

func Registers() []Register { return []Register{3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15} }
