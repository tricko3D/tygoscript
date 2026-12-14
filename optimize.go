package main

import (
	"slices"
	"strconv"
)

type expansion struct {
	callee *fn
	first  int
}

func (f *fn) frameSize() int { return len(f.types) + len(f.scratch) }
func (f *fn) origin(pc int) int {
	if f.origins != nil {
		return f.origins[pc]
	}
	return pc
}
func (p *program) staticTarget(t, method string) string {
	switch p.records[t].kind {
	case "struct":
		return p.method(t, method)
	case "class":
		target := p.method(t, method)
		for other, r := range p.records {
			if r.kind == "class" && p.derived(other, t) && p.method(other, method) != target {
				return ""
			}
		}
		return target
	}
	return ""
}
func (f *fn) pure(o op) bool {
	switch o.k {
	case "const", "mov", "+", "-", "*", "&", "|", "^", "==", "!=", "<", ">", "<=", ">=":
		return true
	case "negative", "convert", "math+", "math-", "math*", "math/", "math==", "math!=", "math<", "math>", "math<=", "math>=":
		return f.types[o.a] != "number" && f.types[o.d] != "number"
	}
	return false
}
func (f *fn) canInline() bool {
	if len(f.ops) > 12 || len(f.ops) == 0 || len(f.types)-f.params > 16 || f.ops[len(f.ops)-1].k != "return" ||
		!(integer(f.result) || floating(f.result) || f.result == "bool") {
		return false
	}
	for _, o := range f.ops[:len(f.ops)-1] {
		if !f.pure(o) || o.d < f.params {
			return false
		}
	}
	return true
}
func (p *program) plan(f *fn) {
	f.context = p
	allocated := map[*fn]int{}
	for pc, call := range f.ops {
		if !f.reachable[pc] {
			continue
		}
		name := call.name
		switch call.k {
		case "method", "spawnMethod":
			name = p.staticTarget(f.types[call.a], call.name)
			if name == "" {
				continue
			}
			if f.direct == nil {
				f.direct = map[int]string{}
			}
			f.direct[pc] = name
			if call.k == "spawnMethod" {
				continue
			}
		case "call":
		default:
			continue
		}
		target := p.funcs[name]
		if target == nil || !target.canInline() {
			continue
		}
		first, ok := allocated[target]
		if !ok {
			first = f.frameSize()
			scratch := target.types[target.params:]
			if first+len(scratch) > 4096 || len(scratch)+len(f.scratch) > 64 {
				continue
			}
			f.scratch = append(f.scratch, scratch...)
			allocated[target] = first
		}
		if f.inline == nil {
			f.inline = map[int]expansion{}
		}
		f.inline[pc] = expansion{target, first}
	}
}
func (site expansion) expand(call op, add func(op)) {
	target := site.callee
	rename := func(slot int) int {
		if slot < target.params {
			return call.args[slot]
		}
		return site.first + slot - target.params
	}
	for _, o := range target.ops {
		if o.k == "return" {
			add(op{k: "mov", a: rename(o.a), d: call.d})
			return
		}
		inputs := o.inputs()
		if len(inputs) > 0 {
			o.a = rename(o.a)
		}
		if len(inputs) > 1 {
			o.b = rename(o.b)
		}
		o.d = rename(o.d)
		add(o)
	}
}
func (f *fn) optimize() *fn {
	out := &fn{name: f.name, params: f.params, result: f.result, types: slices.Concat(f.types, f.scratch), family: f.family}
	starts := make([]int, len(f.ops))
	for pc, o := range f.ops {
		starts[pc] = len(out.ops)
		add := func(op op) {
			out.ops = append(out.ops, op)
			out.origins = append(out.origins, pc)
			out.locations = append(out.locations, f.locations[pc])
		}
		if inline, ok := f.inline[pc]; ok {
			inline.expand(o, add)
		} else {
			add(o)
		}
	}
	for i := range out.ops {
		o := &out.ops[i]
		switch o.k {
		case "jmp", "jz":
			o.d = starts[o.d]
		case "unwrap":
			o.b = starts[o.b]
		}
	}
	out.verify(f.context)
	out.propagate()
	if out.eliminate() {
		out.verify(f.context)
	}
	return out
}
func (f *fn) eliminate() bool {
	changed := false
	for pc, o := range f.ops {
		if f.reachable[pc] && f.pure(o) && !f.live[pc+1].has(o.d) {
			f.ops[pc] = op{k: "nop"}
			changed = true
		}
	}
	return changed
}
func canonicalBits(t string, x uint64) uint64 {
	if !integer(t) {
		return x
	}
	width, _ := strconv.Atoi(t[1:])
	s := 64 - width
	if t[0] == 'i' {
		return uint64(int64(x<<s) >> s)
	}
	return x << s >> s
}
func (f *fn) propagate() {
	single := make([]int, len(f.types))
	for i := range f.params {
		single[i] = 1
	}
	for _, o := range f.ops {
		lo, hi := o.written()
		for i := lo; i < hi; i++ {
			single[i]++
		}
	}
	known := map[int]uint64{}
	for pc, o := range f.ops {
		if !f.pure(o) || !integer(f.types[o.d]) {
			continue
		}
		a, aok := known[o.a]
		b, bok := known[o.b]
		if o.k != "const" && (!aok || len(o.inputs()) == 2 && !bok) {
			continue
		}
		var x uint64
		switch o.k {
		case "const":
			x = o.imm
		case "mov", "convert":
			x = a
		case "negative":
			x = -a
		case "+":
			x = a + b
		case "-":
			x = a - b
		case "*":
			x = a * b
		case "^":
			x = a ^ b
		case "|":
			x = a | b
		case "&":
			x = a & b
		default:
			continue
		}
		x = canonicalBits(f.types[o.d], x)
		f.ops[pc] = op{k: "const", imm: x, d: o.d}
		if single[o.d] == 1 {
			known[o.d] = x
		}
	}
}
