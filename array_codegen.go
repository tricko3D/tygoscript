package main

import isa "tygo/internal/machine"

const (
	bufferData   isa.Register = 14
	bufferLength isa.Register = 15
)

func (e *lowering) arrayOp(pc int, o op) bool {
	a := e.f.access
	if o.k == "length" {
		e.write(o.d, bufferLength)
		return true
	}
	row := o.k == "readRow" || o.k == "writeRow"
	index := e.read(o.b, isa.LHS)
	var valid isa.Label
	e.Compare(index, bufferLength)
	e.When(isa.Below, &valid)
	e.runtime(pc)
	e.Bind(&valid)
	if row {
		e.Constant(isa.Extra, uint64(a.width))
		e.Int(isa.Mul, isa.Extra, index, isa.Extra)
		e.Int(isa.Add, isa.Extra, bufferData, isa.Extra)
		for i, field := range a.columns {
			if o.k == "readRow" {
				d := e.dest(o.d + i)
				e.Field(true, field.value.stride, d, isa.Extra, field.offset)
				e.write(o.d+i, d)
			} else {
				e.Field(false, field.value.stride, e.read(o.args[2+i], isa.RHS), isa.Extra, field.offset)
			}
		}
	} else if o.k == "at" {
		d := e.dest(o.d)
		e.Indexed(true, a.width, d, bufferData, index)
		e.write(o.d, d)
	} else {
		e.Indexed(false, a.width, e.read(o.args[2], isa.RHS), bufferData, index)
	}
	return true
}
