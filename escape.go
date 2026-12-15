package main

import (
	"slices"
	"strings"
)

const maxScalarFields = 32

type promotedRecord struct {
	locals  []int
	changed int
	fields  []int
	methods map[int]expansion
}

type slotUses struct {
	writes int
	reads  []int
}

func (f *fn) uses() []slotUses {
	uses := make([]slotUses, len(f.types))
	for i := range f.params {
		uses[i].writes = 1
	}
	for pc, o := range f.ops {
		lo, hi := o.written()
		for i := lo; i < hi; i++ {
			uses[i].writes++
		}
		for _, i := range o.inputs() {
			uses[i].reads = append(uses[i].reads, pc)
		}
	}
	return uses
}

func (p *program) narrowReferences(f *fn) bool {
	var uses []slotUses
	changed := false
	for _, o := range f.ops {
		if o.k != "copy" || f.types[o.d] == f.types[o.a] || p.records[f.types[o.a]].kind != "class" {
			continue
		}
		if uses == nil {
			uses = f.uses()
		}
		if uses[o.d].writes != 1 {
			continue
		}
		source := f.types[o.a]
		previous := p.records[f.types[o.d]]
		f.types[o.d] = source
		changed = true
		for _, pc := range uses[o.d].reads {
			site := &f.ops[pc]
			if site.a != o.d {
				continue
			}
			switch site.k {
			case "get", "set", "project":
				field := previous.fields[site.imm]
				index := slices.Index(p.records[source].fields, field)
				if index < 0 {
					f.invalid(pc, "missing field %s in %s", field.name, source)
				}
				site.imm = uint64(index)
			case "changed":
				*site = op{k: "const", d: site.d}
			}
		}
	}
	return changed
}

func (p *program) canPromoteMethod(target *fn, getter bool) bool {
	if target == nil || p.managed(target.result) || len(target.ops) > 32 || target.ops[len(target.ops)-1].k != "return" {
		return false
	}
	for _, t := range target.types[1:] {
		if p.managed(t) {
			return false
		}
	}
	for _, o := range target.ops[:len(target.ops)-1] {
		switch o.k {
		case "get":
			if o.a != 0 || o.d < target.params {
				return false
			}
		case "set":
			if o.a != 0 || getter {
				return false
			}
		default:
			if !target.pure(o) || o.d < target.params {
				return false
			}
		}
	}
	return true
}
func (p *program) analyzeRecord(f *fn, pc int, allocation op, rows bool, uses []slotUses) (*promotedRecord, []string) {
	t := f.types[allocation.d]
	r := p.records[t]
	if r.base != "" || len(r.fields) == 0 || uses[allocation.d].writes != 1 {
		return nil, nil
	}
	rowCandidate := rows && r.kind == "struct" && len(r.fields) <= maxScalarFields
	if allocation.k == "at" {
		if !rowCandidate || !is(f.types[allocation.a], "Array") {
			return nil, nil
		}
	} else {
		if len(allocation.args) != len(r.fields) {
			return nil, nil
		}
		if ctor, ok := p.defs[t+".constructor"]; ok && !ctor.synthetic {
			return nil, nil
		}
	}
	plan := &promotedRecord{fields: make([]int, len(r.fields)), methods: map[int]expansion{}, locals: []int{allocation.d}, changed: -1}
	var types []string
	for i, field := range r.fields {
		if p.managed(field.t) {
			return nil, nil
		}
		plan.fields[i] = len(f.types) + len(types)
		types = append(types, field.t)
	}
	for cursor := 0; cursor < len(plan.locals); cursor++ {
		v := plan.locals[cursor]
		for _, i := range uses[v].reads {
			o := f.ops[i]
			if i <= pc {
				return nil, nil
			}
			if o.k == "copy" {
				transfer := v == allocation.d && i == pc+1 && len(uses[v].reads) == 1
				if o.d <= v || f.types[o.d] != t || uses[o.d].writes != 1 || !transfer && r.kind != "class" {
					return nil, nil
				}
				plan.locals = append(plan.locals, o.d)
				continue
			}
			if rowCandidate && o.k == "put" && o.args[2] == v && f.types[o.a] == "Array<"+t+">" {
				continue
			}
			if o.a != v || slices.Contains(o.inputs()[1:], v) {
				return nil, nil
			}
			switch o.k {
			case "get", "set":
			case "changed":
				if !rowCandidate {
					return nil, nil
				}
				if plan.changed < 0 {
					plan.changed = len(f.types) + len(types)
					types = append(types, "bool")
				}
			case "method":
				key := typeKey(p.method(t, o.name), o.typeArgs)
				target := p.funcs[key]
				if !p.canPromoteMethod(target, strings.HasPrefix(o.name, "get#")) {
					return nil, nil
				}
				plan.methods[i] = expansion{callee: target, first: len(f.types) + len(types), fields: plan.fields}
				types = append(types, target.types[target.params:]...)
			default:
				return nil, nil
			}
			if len(types)+len(f.types) > 4096 {
				return nil, nil
			}
		}
	}
	if len(types)+len(f.types) > 4096 {
		return nil, nil
	}
	return plan, types
}

func (plan *promotedRecord) dirty(add func(op)) {
	if plan.changed >= 0 {
		add(op{k: "const", imm: 1, d: plan.changed})
	}
}

func (p *program) scalarize(f *fn, rows bool) bool {
	records := map[int]*promotedRecord{}
	constructions := map[int]*promotedRecord{}
	var uses []slotUses
	for i, o := range f.ops {
		if (o.k != "record" && (!rows || o.k != "at")) || i+1 >= len(f.ops) {
			continue
		}
		if uses == nil {
			uses = f.uses()
		}
		plan, more := p.analyzeRecord(f, i, o, rows, uses)
		if plan == nil {
			continue
		}
		f.types = append(f.types, more...)
		for _, slot := range plan.locals {
			records[slot] = plan
		}
		constructions[i] = plan
	}
	if len(records) == 0 {
		return false
	}
	out := fn{}
	f.rewrite(&out, func(pc int, o op, add func(op)) {
		if plan := constructions[pc]; plan != nil {
			if o.k == "at" {
				add(op{k: "readRow", d: plan.fields[0], args: o.args, a: o.a, b: o.b, name: f.types[o.d], imm: uint64(len(plan.fields))})
			} else {
				add(op{k: "pack", args: o.args, d: plan.fields[0]})
			}
			if plan.changed >= 0 {
				add(op{k: "const", d: plan.changed})
			}
			return
		}
		if o.k == "put" {
			if plan := records[o.args[2]]; plan != nil {
				add(op{k: "writeRow", a: o.a, b: o.b, d: o.d, args: slices.Concat(o.args[:2], plan.fields), name: f.types[o.args[2]], imm: uint64(len(plan.fields))})
				return
			}
		}
		if plan := records[o.a]; plan != nil {
			switch o.k {
			case "copy":
				add(op{k: "nop"})
				return
			case "get":
				add(op{k: "mov", a: plan.fields[o.imm], d: o.d})
				return
			case "set":
				add(op{k: "mov", a: o.b, d: plan.fields[o.imm]})
				plan.dirty(add)
				return
			case "changed":
				add(op{k: "mov", a: plan.changed, d: o.d})
				return
			case "method":
				site := plan.methods[pc]
				site.expand(o, add)
				if plan.changed >= 0 && slices.ContainsFunc(site.callee.ops, func(op op) bool { return op.k == "set" }) {
					plan.dirty(add)
				}
				return
			}
		}
		add(o)
	})
	f.ops = out.ops
	f.locations = out.locations
	return true
}
