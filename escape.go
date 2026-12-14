package main

import "slices"

func (b *builder) scalarize() {
	for i, o := range b.ops {
		if o.k != "record" || i+1 >= len(b.ops) {
			continue
		}
		next := b.ops[i+1]
		t := b.types[o.d]
		if b.records[t].kind != "struct" || next.k != "copy" || next.a != o.d || b.types[next.d] != t || len(b.types)+len(o.args) > 4096 {
			continue
		}
		safe := true
		for _, f := range b.records[t].fields {
			if b.managed(f.t) {
				safe = false
			}
		}
		v := next.d
		for _, use := range b.ops[i+2:] {
			if use.k == "jmp" || use.k == "jz" {
				continue
			}
			if use.d == v || use.b == v || slices.Contains(use.args, v) || use.a == v && use.k != "get" && use.k != "set" {
				safe = false
				break
			}
		}
		if !safe {
			continue
		}
		slots := make([]int, len(o.args))
		for j, f := range b.records[t].fields {
			slots[j] = b.slot(f.t)
		}
		b.ops[i] = op{k: "pack", args: o.args, d: len(b.types) - len(slots)}
		b.ops[i+1] = op{k: "nop"}
		for j := i + 2; j < len(b.ops); j++ {
			u := b.ops[j]
			if u.a == v {
				switch u.k {
				case "get":
					b.ops[j] = op{k: "mov", a: slots[u.imm], d: u.d}
				case "set":
					b.ops[j] = op{k: "mov", a: u.b, d: slots[u.imm]}
				}
			}
		}
	}
}
