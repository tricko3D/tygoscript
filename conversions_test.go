package main

import (
	"fmt"
	"math"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestAdaptiveFloatSingleRounding(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	function main(){
		let x:i64 = 4611686293305294849;
		assert(f32(x)==f32(number(x)));
		assert(f32(-x)==f32(number(-x)));
	}`)
	for _, tier := range []policy{baseline, optimized} {
		p.funcs["main"].machine.policy = tier
		p.execute("main")
	}
}

func independentBits(t string, v uint64) uint64 {
	switch t {
	case "i8":
		return uint64(int8(v))
	case "i16":
		return uint64(int16(v))
	case "i32":
		return uint64(int32(v))
	case "i64", "u64":
		return v
	case "u8":
		return uint64(uint8(v))
	case "u16":
		return uint64(uint16(v))
	case "u32":
		return uint64(uint32(v))
	default:
		panic(t)
	}
}

func TestIntegerConversions(t *testing.T) {
	isolate(t)
	integers := []string{"i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64"}
	rng := rand.New(rand.NewPCG(13, 17))
	values := []uint64{0, 1, math.MaxUint64, math.MaxInt64, 1 << 63, 1<<63 + 1}
	for i := range 64 {
		bit := uint64(1) << i
		values = append(values, bit-1, bit, bit+1)
		if i >= 24 {
			midpoint := bit + bit>>24
			values = append(values, midpoint-1, midpoint, midpoint+1)
		}
	}
	for range 200 {
		values = append(values, rng.Uint64())
	}
	for _, from := range integers {
		for _, to := range append(integers, "f32", "f64", "number") {
			name := from + "-" + to
			t.Run(name, func(t *testing.T) {
				m := compileSource(t, fmt.Sprintf("function cast(x:%s):%s{return %s(x);}", from, to, to))
				for _, v := range values {
					x := independentBits(from, v)
					n := new(big.Int).SetUint64(x)
					if from[0] == 'i' {
						n.SetInt64(int64(x))
					}
					z := new(big.Float).SetInt(n)
					var want val
					switch to {
					case "f32":
						y, _ := z.Float32()
						want.bits = uint64(math.Float32bits(y))
					case "f64":
						y, _ := z.Float64()
						want.bits = math.Float64bits(y)
					case "number":
						if n.IsInt64() {
							want.ref = n.Int64()
						} else {
							want.ref, _ = z.Float64()
						}
					default:
						want.bits = independentBits(to, x)
					}
					for _, tier := range []policy{baseline, optimized} {
						m.funcs["cast"].machine.policy = tier
						got := m.run("cast", []val{{bits: x}})
						if got != want {
							t.Fatalf("tier %d %s %s got %v want %v", tier, name, n, got, want)
						}
					}
				}
			})
		}
	}
}

func TestCheckedIntegerConversions(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	function main(){
		assert((tryInt<i8>(-128.0)??0)==-128);
		assert((tryInt<i8>(128.0)??0)==0);
		assert((tryInt<u8>(255.0)??0)==255);
		assert((tryInt<u8>(256.0)??0)==0);
		assert((tryInt<u32>(-1)??7)==7);
		assert((tryInt<u32>(-0.0)??7)==0);
		assert((tryInt<i16>(f32(1.25))??7)==7);
		assert((tryInt<i32>(0.0/0.0)??7)==7);
		assert((tryInt<i64>(1.0/0.0)??7)==7);
		assert((tryInt<i64>(-9223372036854775808.0)??7)==-9223372036854775808);
		assert((tryInt<i64>(9223372036854775808.0)??7)==7);
		assert((tryInt<u64>(18446744073709551616.0)??7)==7);
		assert((tryInt<u64>(18446744073709549568.0)??0)==18446744073709549568);
		let wide:u64=18446744073709551615;
		assert((tryInt<i64>(wide)??7)==7);
		assert((tryInt<u64>(wide)??0)==wide);
		assert((tryInt<i64>(number(9223372036854775807))??7)==9223372036854775807);
		assert((tryInt<i64>(number(9007199254740993))??7)==9007199254740993);
		assert((tryInt<i32>(number(42.0))??0)==42);
		assert((tryInt<i16>(number(1)/2)??7)==7);
	}`)
	for range 12 {
		p.execute("main")
	}
	for _, bad := range []string{"tryInt<string>(0)", "tryInt(0)", "tryInt<i64>(true)", "tryInt<i64>(0,1)"} {
		rejects(t, func() { compileSource(t, "function f(){"+bad+";}") }, "tryInt")
	}
	for _, s := range []string{"i64(f32(1.0))", "u8(number(123))"} {
		rejects(t, func() { compileSource(t, strings.Replace("function f(){EXPR;}", "EXPR", s, 1)) }, "integer conversion")
	}
}
