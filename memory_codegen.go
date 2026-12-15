package main

import (
	"strings"
	isa "tygo/internal/machine"
)

type memoryAccess struct {
	slot, width     int
	write           bool
	columns         []column
	fields, mutable uint32
	methods         map[int]bool
}

func (p *program) classFields(t string, o op, target *fn) (fields, mutable uint32) {
	r := p.records[t]
	if r.kind != "class" {
		return
	}
	access := func(field op) bool {
		if field.imm >= maxScalarFields || field.imm >= uint64(len(r.fields)) || p.managed(r.fields[field.imm].t) {
			return false
		}
		fields |= 1 << field.imm
		if field.k == "set" {
			mutable |= 1 << field.imm
		}
		return true
	}
	if o.k != "method" {
		access(o)
		return
	}
	if !p.canPromoteMethod(target, strings.HasPrefix(o.name, "get#")) {
		return
	}
	for _, inst := range target.ops {
		if (inst.k == "get" || inst.k == "set") && !access(inst) {
			return 0, 0
		}
	}
	return
}

func (p *program) selectMemory(f *fn) *memoryAccess {
	var best *memoryAccess
	plans := map[int]*memoryAccess{}
	score := map[int]int{}
	planFor := func(slot int) *memoryAccess {
		a := plans[slot]
		if a == nil {
			a = &memoryAccess{slot: slot}
			plans[slot] = a
		}
		return a
	}
	weights := f.loopDepth()
	for pc, o := range f.ops {
		if !f.reachable[pc] {
			continue
		}
		cost := 1
		switch o.k {
		case "get", "set", "method":
			fields, mutable := p.classFields(f.types[o.a], o, p.funcs[f.direct[pc]])
			if fields == 0 {
				continue
			}
			plan := planFor(o.a)
			plan.fields |= fields
			plan.mutable |= mutable
			plan.write = plan.mutable != 0
			if o.k == "method" {
				if plan.methods == nil {
					plan.methods = map[int]bool{}
				}
				plan.methods[pc] = true
				cost += 4
			}
		case "at", "put", "length", "readRow", "writeRow":
			t := f.types[o.a]
			if !is(t, "Array") {
				continue
			}
			element := inner(t)
			row := o.k == "readRow" || o.k == "writeRow"
			if p.managed(element) && o.k != "length" && !row {
				continue
			}
			plan := planFor(o.a)
			if o.k != "length" {
				l := p.layout(element)
				plan.width = l.stride
				plan.columns = l.columns
				plan.write = plan.write || o.k == "put" || o.k == "writeRow"
				cost += 3 + len(l.columns)
			}
		default:
			continue
		}
		score[o.a] += cost << min(weights[pc]*3, 15)
		if best == nil || score[o.a] > score[best.slot] {
			best = plans[o.a]
		}
	}
	return best
}

func (a *memoryAccess) handles(o op) bool {
	if a == nil || a.slot != o.a {
		return false
	}
	switch o.k {
	case "get":
		return a.fields&(1<<o.imm) != 0
	case "set":
		return a.mutable&(1<<o.imm) != 0
	case "length":
		return a.fields == 0
	case "at", "put":
		return a.width != 0 && len(a.columns) == 0
	case "readRow", "writeRow":
		return a.width != 0 && len(a.columns) > 0
	}
	return false
}

func (e *lowering) memoryOp(pc int, o op) bool {
	if !e.f.access.handles(o) {
		return false
	}
	switch o.k {
	case "get":
		d := e.dest(o.d)
		e.Field(true, 8, d, bufferData, int(o.imm)*8)
		e.write(o.d, d)
	case "set":
		e.Field(false, 8, e.read(o.b, isa.LHS), bufferData, int(o.imm)*8)
	default:
		return e.arrayOp(pc, o)
	}
	return true
}
