package main

import (
	"cmp"
	"math"
	"math/big"
	"strconv"
	"strings"
)

func floatBits(t string, x float64) uint64 {
	if t == "f32" {
		return uint64(math.Float32bits(float32(x)))
	}
	return math.Float64bits(x)
}
func convert(from, to string, x val) val {
	if integer(to) {
		width, _ := strconv.Atoi(to[1:])
		s := 64 - width
		v := x.bits << s
		if to[0] == 'i' {
			return val{bits: uint64(int64(v) >> s)}
		}
		return val{bits: v >> s}
	}
	var n any
	if integer(from) {
		if from[0] == 'u' && x.bits > math.MaxInt64 {
			n = float64(x.bits)
		} else {
			n = int64(x.bits)
		}
	} else {
		n = num(from, x)
	}
	if to == "number" {
		return val{ref: n}
	}
	if to == "f32" {
		if integer(from) && from[0] == 'u' {
			return val{bits: uint64(math.Float32bits(float32(x.bits)))}
		}
		if exact, ok := n.(int64); ok {
			return val{bits: uint64(math.Float32bits(float32(exact)))}
		}
	}
	return val{bits: floatBits(to, real(n))}
}

func checkedInteger(from, to string, x val) val {
	if from == "number" {
		if exact, ok := x.ref.(int64); ok {
			from, x = "i64", val{bits: uint64(exact)}
		}
	}
	if integer(from) {
		narrow := convert(from, to, x)
		if narrow.bits != x.bits || from[0] != to[0] && int64(x.bits) < 0 {
			return val{}
		}
		return some(narrow)
	}
	f := num(from, x).(float64)
	if math.Trunc(f) != f {
		return val{}
	}
	width, _ := strconv.Atoi(to[1:])
	if to[0] == 'i' {
		limit := math.Ldexp(1, width-1)
		if f < -limit || f >= limit {
			return val{}
		}
		return some(val{bits: uint64(int64(f))})
	}
	if f < 0 || f >= math.Ldexp(1, width) {
		return val{}
	}
	return some(val{bits: uint64(f)})
}
func numeric(t string) bool          { return integer(t) || floating(t) || t == "number" }
func isNumericLiteral(x string) bool { return x != "" && x[0] >= '0' && x[0] <= '9' }
func floatLiteral(lit string) bool {
	lit = strings.TrimPrefix(lit, "-")
	if strings.HasPrefix(lit, "0x") || strings.HasPrefix(lit, "0X") {
		return strings.ContainsAny(lit, ".pP")
	}
	return strings.ContainsAny(lit, ".eE")
}
func (b *builder) literal(x, t string) int {
	fp := floatLiteral(x)
	t = unionHint(t, func(candidate string) bool { return numeric(candidate) && (!fp || !integer(candidate)) })
	if !numeric(t) {
		t = "i64"
		if fp {
			t = "f64"
		}
	}
	if integer(t) {
		width, _ := strconv.Atoi(t[1:])
		var v uint64
		var err error
		if t[0] == 'i' {
			var signed int64
			signed, err = strconv.ParseInt(x, 0, width)
			v = uint64(signed)
		} else {
			v, err = strconv.ParseUint(x, 0, width)
		}
		if err != nil {
			b.bad("literal outside " + t)
		}
		return b.value(t, op{k: "const", imm: v})
	}
	if t == "number" && !fp {
		if v, err := strconv.ParseInt(x, 0, 64); err == nil {
			return b.value(t, op{k: "number", imm: uint64(v)})
		}
	}
	width := 64
	if t == "f32" {
		width = 32
	}
	var f float64
	if fp {
		var err error
		f, err = strconv.ParseFloat(x, width)
		if err != nil {
			b.bad("literal outside " + t)
		}
	} else {
		n, ok := new(big.Int).SetString(x, 0)
		if !ok {
			b.bad("invalid integer")
		}
		if width == 32 {
			narrow, _ := new(big.Float).SetInt(n).Float32()
			f = float64(narrow)
		} else {
			f, _ = n.Float64()
		}
		if math.IsInf(f, 0) {
			b.bad("literal outside " + t)
		}
	}
	if t == "number" {
		return b.value(t, op{k: "number", name: "float", imm: math.Float64bits(f)})
	}
	return b.value(t, op{k: "const", imm: floatBits(t, f)})
}
func num(t string, v val) any {
	switch t {
	case "number":
		return v.ref
	case "f32":
		return float64(math.Float32frombits(uint32(v.bits)))
	case "f64":
		return math.Float64frombits(v.bits)
	}
	panic("invalid floating operand " + t)
}
func real(n any) float64 {
	if x, ok := n.(int64); ok {
		return float64(x)
	}
	return n.(float64)
}
func negate(t string, x val) val {
	switch t {
	case "number":
		if i, ok := x.ref.(int64); ok && i != math.MinInt64 {
			return val{ref: -i}
		}
		return val{ref: -real(x.ref)}
	case "f32":
		return val{bits: x.bits ^ 1<<31}
	case "f64":
		return val{bits: x.bits ^ 1<<63}
	default:
		return convert(t, t, val{bits: 0 - x.bits})
	}
}
func compare(op string, c int) val {
	switch op {
	case "==":
		return boolean(c == 0)
	case "!=":
		return boolean(c != 0)
	case "<":
		return boolean(c < 0)
	case ">":
		return boolean(c > 0)
	case "<=":
		return boolean(c <= 0)
	case ">=":
		return boolean(c >= 0)
	}
	panic("invalid comparison " + op)
}
func compareIntFloat(i int64, f float64) int {
	if f >= 0x1p63 {
		return -1
	}
	if f < -0x1p63 {
		return 1
	}
	if v := cmp.Compare(i, int64(f)); v != 0 {
		return v
	}
	return cmp.Compare(float64(i), f)
}
func promotedInteger(op string, i, j int64) val {
	switch op {
	case "+":
		if z := i + j; (i^z)&(j^z) >= 0 {
			return val{ref: z}
		}
	case "-":
		if z := i - j; (i^j)&(i^z) >= 0 {
			return val{ref: z}
		}
	case "*":
		if z := i * j; i == 0 || i != -1 && z/i == j || i == -1 && j != math.MinInt64 {
			return val{ref: z}
		}
	case "%":
		if j == 0 {
			return val{ref: math.NaN()}
		}
		return val{ref: i % j}
	case "/":
		if j == 0 {
			return val{ref: float64(i) / float64(j)}
		}
		if i == math.MinInt64 && j == -1 {
			return val{ref: float64(0x1p63)}
		}
		if i%j == 0 {
			return val{ref: i / j}
		}
		f, _ := big.NewRat(i, j).Float64()
		return val{ref: f}
	default:
		return compare(op, cmp.Compare(i, j))
	}
	p, q := big.NewInt(i), big.NewInt(j)
	switch op {
	case "+":
		p.Add(p, q)
	case "-":
		p.Sub(p, q)
	case "*":
		p.Mul(p, q)
	}
	f, _ := p.Float64()
	return val{ref: f}
}
func arithmetic(t, op string, a, b val) val {
	x, y := num(t, a), num(t, b)
	i, left := x.(int64)
	j, right := y.(int64)
	if left && right {
		return promotedInteger(op, i, j)
	}
	l, r := real(x), real(y)
	var z float64
	switch op {
	case "+":
		z = l + r
	case "-":
		z = l - r
	case "*":
		z = l * r
	case "/":
		z = l / r
	case "%":
		z = math.Mod(l, r)
	default:
		if math.IsNaN(l) || math.IsNaN(r) {
			return boolean(op == "!=")
		}
		if left {
			return compare(op, compareIntFloat(i, r))
		}
		if right {
			return compare(op, -compareIntFloat(j, l))
		}
		return compare(op, cmp.Compare(l, r))
	}
	if t == "number" {
		return val{ref: z}
	}
	return val{bits: floatBits(t, z)}
}
