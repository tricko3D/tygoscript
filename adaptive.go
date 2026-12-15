package main

import isa "tygo/internal/machine"

func (f *fn) nativeAdaptive(o op) bool {
	if f.frameSize() > 2048 {
		return false
	}
	switch o.k {
	case "number":
		return true
	case "copy":
		return f.types[o.d] == "number"
	case "math+", "math-", "math*", "math/", "math%", "math==", "math!=", "math<", "math>", "math<=", "math>=":
		return f.types[o.a] == "number"
	}
	return false
}

func (e *lowering) adaptive(pc int, o op) bool {
	f := e.f
	if !f.nativeAdaptive(o) {
		return false
	}
	width := len(f.types)
	switch o.k {
	case "number":
		r := e.dest(o.d)
		e.Constant(r, o.imm)
		e.write(o.d, r)
		if o.name == "float" {
			e.Constant(isa.Extra, 1)
			e.Store(isa.Extra, width+o.d)
		} else {
			e.Store(isa.Zero, width+o.d)
		}
		return true
	case "copy":
		e.write(o.d, e.read(o.a, isa.LHS))
		e.Load(isa.Extra, width+o.a)
		e.Store(isa.Extra, width+o.d)
		return true
	}
	var slow, fp, done isa.Label
	x, y := e.read(o.a, isa.LHS), e.read(o.b, isa.RHS)
	e.Load(isa.Scratch, width+o.a)
	e.Load(isa.Extra, width+o.b)
	e.WhenNonzero(isa.Scratch, &fp)
	e.WhenNonzero(isa.Extra, &fp)
	switch o.k {
	case "math+", "math-":
		k := isa.Adds
		if o.k == "math-" {
			k = isa.Subs
		}
		e.Int(k, isa.Scratch, x, y)
		e.When(isa.Overflow, &slow)
	case "math*":
		e.Product(x, y)
		e.CompareSign(isa.Extra, isa.Scratch)
		e.When(isa.NotEqual, &slow)
	case "math/", "math%":
		e.WhenZero(y, &slow)
		e.Divide(true, x, y, true)
		if o.k == "math/" {
			e.WhenNonzero(isa.Extra, &slow)
			var valid isa.Label
			e.Constant(isa.Extra, 1<<63)
			e.Compare(x, isa.Extra)
			e.When(isa.NotEqual, &valid)
			e.Constant(isa.Extra, ^uint64(0))
			e.Compare(y, isa.Extra)
			e.When(isa.Equal, &slow)
			e.Bind(&valid)
		} else {
			e.Move(isa.Scratch, isa.Extra)
		}
	default:
		e.Compare(x, y)
		e.Flag(isa.Scratch, signedConditions[o.k[4:]])
	}
	e.write(o.d, isa.Scratch)
	if f.types[o.d] == "number" {
		e.Store(isa.Zero, width+o.d)
	}
	e.Jump(&done)
	e.Bind(&fp)
	if c, ok := floatConditions[o.k]; ok {
		e.WhenZero(isa.Scratch, &slow)
		e.WhenZero(isa.Extra, &slow)
		e.FloatInput(isa.Double, 0, x)
		e.FloatInput(isa.Double, 1, y)
		e.FloatCompare(isa.Double)
		e.Flag(isa.Scratch, c)
		e.write(o.d, isa.Scratch)
		e.Jump(&done)
	} else if op, ok := floatOps[o.k]; ok {
		e.widen(0, x, isa.Scratch)
		e.widen(1, y, isa.Extra)
		e.Float(isa.Double, op)
		e.FloatResult(isa.Double, isa.Scratch)
		e.write(o.d, isa.Scratch)
		e.Constant(isa.Extra, 1)
		e.Store(isa.Extra, width+o.d)
		e.Jump(&done)
	}
	e.Bind(&slow)
	e.runtime(pc)
	e.Bind(&done)
	return true
}
func (e *lowering) widen(dest uint32, x, tag isa.Register) {
	var fp, done isa.Label
	e.WhenNonzero(tag, &fp)
	e.IntToFloat(isa.Double, dest, x, true)
	e.Jump(&done)
	e.Bind(&fp)
	e.FloatInput(isa.Double, dest, x)
	e.Bind(&done)
}
