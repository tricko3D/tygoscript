package main

import arm "tygo/internal/arm64"

func (e *lowering) adaptive(pc int, o op) bool {
	f := e.f
	width := len(f.types)
	switch o.k {
	case "number":
		r := e.dest(o.d)
		e.Constant(r, o.imm)
		e.write(o.d, r)
		if o.name == "float" {
			e.Constant(arm.Extra, 1)
			e.Store(arm.Extra, width+o.d)
		} else {
			e.Store(arm.Zero, width+o.d)
		}
		return true
	case "copy":
		if f.types[o.d] != "number" {
			return false
		}
		e.write(o.d, e.read(o.a, arm.LHS))
		e.Load(arm.Extra, width+o.a)
		e.Store(arm.Extra, width+o.d)
		return true
	case "math+", "math-", "math*", "math/", "math%", "math==", "math!=", "math<", "math>", "math<=", "math>=":
		if f.types[o.a] != "number" {
			return false
		}
	default:
		return false
	}
	var slow, fp, done arm.Label
	x, y := e.read(o.a, arm.LHS), e.read(o.b, arm.RHS)
	e.Load(arm.Scratch, width+o.a)
	e.Load(arm.Extra, width+o.b)
	e.WhenNonzero(arm.Scratch, &fp)
	e.WhenNonzero(arm.Extra, &fp)
	switch o.k {
	case "math+", "math-":
		k := arm.Adds
		if o.k == "math-" {
			k = arm.Subs
		}
		e.Int(k, arm.Scratch, x, y)
		e.When(arm.Overflow, &slow)
	case "math*":
		e.Int(arm.Mul, arm.Scratch, x, y)
		e.Int(arm.HighProduct, arm.Extra, x, y)
		e.CompareSign(arm.Extra, arm.Scratch)
		e.When(arm.NotEqual, &slow)
	case "math/", "math%":
		e.WhenZero(y, &slow)
		e.Int(arm.SignedDivide, arm.Scratch, x, y)
		e.Remainder(arm.Extra, x, arm.Scratch, y)
		if o.k == "math/" {
			e.WhenNonzero(arm.Extra, &slow)
			var valid arm.Label
			e.Constant(arm.Extra, 1<<63)
			e.Compare(x, arm.Extra)
			e.When(arm.NotEqual, &valid)
			e.Constant(arm.Extra, ^uint64(0))
			e.Compare(y, arm.Extra)
			e.When(arm.Equal, &slow)
			e.Bind(&valid)
		} else {
			e.Move(arm.Scratch, arm.Extra)
		}
	default:
		e.Compare(x, y)
		e.Flag(arm.Scratch, signedConditions[o.k[4:]])
	}
	e.write(o.d, arm.Scratch)
	if f.types[o.d] == "number" {
		e.Store(arm.Zero, width+o.d)
	}
	e.Jump(&done)
	e.Bind(&fp)
	if c, ok := floatConditions[o.k]; ok {
		e.WhenZero(arm.Scratch, &slow)
		e.WhenZero(arm.Extra, &slow)
		e.FloatInput(arm.Double, 0, x)
		e.FloatInput(arm.Double, 1, y)
		e.FloatCompare(arm.Double)
		e.Flag(arm.Scratch, c)
		e.write(o.d, arm.Scratch)
		e.Jump(&done)
	} else if op, ok := floatOps[o.k]; ok {
		e.widen(0, x, arm.Scratch)
		e.widen(1, y, arm.Extra)
		e.Float(arm.Double, op)
		e.FloatResult(arm.Double, arm.Scratch)
		e.write(o.d, arm.Scratch)
		e.Constant(arm.Extra, 1)
		e.Store(arm.Extra, width+o.d)
		e.Jump(&done)
	}
	e.Bind(&slow)
	e.runtime(pc)
	e.Bind(&done)
	return true
}
func (e *lowering) widen(dest uint32, x, tag arm.Register) {
	var fp, done arm.Label
	e.WhenNonzero(tag, &fp)
	e.IntToFloat(arm.Double, dest, x, true)
	e.Jump(&done)
	e.Bind(&fp)
	e.FloatInput(arm.Double, dest, x)
	e.Bind(&done)
}
