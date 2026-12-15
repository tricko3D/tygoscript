//go:build !minimal && !tygo_no_math

package main

import "math"

func init() {
	const module = "std/math"
	for name, op := range map[string]func(float64) float64{
		"sqrt": math.Sqrt, "sin": math.Sin, "cos": math.Cos, "tan": math.Tan, "abs": math.Abs,
		"asin": math.Asin, "acos": math.Acos, "atan": math.Atan, "log": math.Log, "exp": math.Exp,
		"floor": math.Floor, "ceil": math.Ceil, "round": math.Round, "trunc": math.Trunc,
	} {
		provide(module, name+"(x:f64):f64", func(_ *task, _ []string, a []val) val {
			return val{bits: math.Float64bits(op(math.Float64frombits(a[0].bits)))}
		})
	}
	for name, op := range map[string]func(float64, float64) float64{
		"pow": math.Pow, "atan2": math.Atan2, "hypot": math.Hypot, "min": math.Min, "max": math.Max,
	} {
		provide(module, name+"(x:f64,y:f64):f64", func(_ *task, _ []string, a []val) val {
			x, y := math.Float64frombits(a[0].bits), math.Float64frombits(a[1].bits)
			return val{bits: math.Float64bits(op(x, y))}
		})
	}
	provide(module, "pi():f64", func(_ *task, _ []string, _ []val) val { return val{bits: math.Float64bits(math.Pi)} })
}
