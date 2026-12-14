package main

import (
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestNumericLiterals(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 struct V{n:i64}
 function main(){
  let min:i8=-128
  assert(min==i8(128))
  let a:number=-9223372036854775808
  assert(a+9223372036854775807 == -1)
  let b:number=9007199254740993
  assert(b!=9007199254740992.0)
  assert(b>9007199254740992.0)
  let c:number=9007199254740992.0
  assert(c<b)
  let n:number=1
  let nan=n%0
  assert(nan!=nan)
  let f:f32=-0.0
  assert(f32(1)/f<0)
  assert(1.0 / -0.0<0)
  let d:number=-0.0
  assert(number(1)/d<0)
  let e:number=0xdead
  assert(e==57005)
  assert(0xDEAD==57005)
  let v=V(3);assert(-v.n== -3)
 }`)
	for range 20 {
		m.execute("main")
	}
	for _, literal := range []string{"let x:f32=1e40", "let x:i8=-129", "let x:u8=256", "let x:i32=1.5"} {
		rejects(t, func() { compileSource(t, "function main(){"+literal+"}") }, "outside")
	}
}

func TestAdaptiveDifferential(t *testing.T) {
	isolate(t)
	rng := rand.New(rand.NewPCG(1234, 5678))
	edge := []int64{0, 1, -1, 2, -2, math.MaxInt64, math.MinInt64, math.MinInt64 + 1, math.MaxInt64 - 1, 1<<53 - 1, 1 << 53, 1<<53 + 1, 1 << 32, -1 << 32}
	for _, op := range []string{"+", "-", "*", "/", "%"} {
		t.Run(op, func(t *testing.T) {
			m := compileSource(t, fmt.Sprintf("function f(x:number,y:number):number{return x%s y}", op))
			for i := range 1600 {
				a, b := int64(rng.Uint64()), int64(rng.Uint64())
				if i < len(edge)*len(edge) {
					a, b = edge[i/len(edge)], edge[i%len(edge)]
				} else if i%2 == 0 {
					a, b = int64(int32(a)), int64(int32(b))
				}
				if b == 0 && (op == "/" || op == "%") {
					continue
				}
				x, y := big.NewRat(a, 1), big.NewRat(b, 1)
				switch op {
				case "+":
					x.Add(x, y)
				case "-":
					x.Sub(x, y)
				case "*":
					x.Mul(x, y)
				case "/":
					x.Quo(x, y)
				case "%":
					x.SetInt(new(big.Int).Rem(x.Num(), y.Num()))
				}
				var want any
				if x.IsInt() && x.Num().IsInt64() {
					want = x.Num().Int64()
				} else {
					want, _ = x.Float64()
				}
				f := m.funcs["f"]
				for _, tier := range []policy{baseline, optimized} {
					f.machine.policy = tier
					got := m.run("f", []val{{ref: a}, {ref: b}}).ref
					if got != want {
						t.Fatalf("%d %s %d => %T %v, want %T %v", a, op, b, got, got, want, want)
					}
				}
			}
		})
	}
}

func TestExactMixedComparison(t *testing.T) {
	rng := rand.New(rand.NewPCG(32, 64))
	for j := range 10000 {
		i := int64(rng.Uint64())
		f := math.Float64frombits(rng.Uint64())
		if j%2 == 0 {
			f = float64(i)
		}
		if math.IsInf(f, 0) || math.IsNaN(f) {
			continue
		}
		want := big.NewRat(i, 1).Cmp(new(big.Rat).SetFloat64(f))
		if got := compareIntFloat(i, f); got != want {
			t.Fatalf("%d <=> %g got %d want %d", i, f, got, want)
		}
	}
}
func TestNativeFloatDifferential(t *testing.T) {
	isolate(t)
	rng := rand.New(rand.NewPCG(34, 68))
	for _, typ := range []string{"f32", "f64"} {
		for _, op := range []string{"+", "-", "*", "/"} {
			m := compileSource(t, fmt.Sprintf("function f(x:%s,y:%s):%s{return x%s y}", typ, typ, typ, op))
			for range 1024 {
				x, y := rng.Uint64(), rng.Uint64()
				if typ == "f32" {
					x, y = uint64(uint32(x)), uint64(uint32(y))
				}
				a, b := val{bits: x}, val{bits: y}
				var want float64
				if typ == "f32" {
					l, r := math.Float32frombits(uint32(x)), math.Float32frombits(uint32(y))
					switch op {
					case "+":
						want = float64(l + r)
					case "-":
						want = float64(l - r)
					case "*":
						want = float64(l * r)
					case "/":
						want = float64(l / r)
					}
				} else {
					l, r := math.Float64frombits(x), math.Float64frombits(y)
					switch op {
					case "+":
						want = l + r
					case "-":
						want = l - r
					case "*":
						want = l * r
					case "/":
						want = l / r
					}
				}
				for _, tier := range []policy{baseline, optimized} {
					m.funcs["f"].machine.policy = tier
					got := m.run("f", []val{a, b})
					if got.bits != floatBits(typ, want) && !(math.IsNaN(want) && math.IsNaN(num(typ, got).(float64))) {
						t.Fatalf("%s %x %s %x got %x want %x", typ, x, op, y, got.bits, floatBits(typ, want))
					}
				}
			}
		}
	}
}
