package main

import (
	"fmt"
	"tygo/internal/syntax"
)

func (p *program) defaultConstructor(t, module string) {
	r := p.records[t]
	key := t + ".constructor"
	if _, ok := p.defs[key]; ok || r.kind != "class" {
		return
	}
	d := decl{at: r.at, owner: t, module: module, access: "public", ret: "void", synthetic: true}
	d.params = []field{{"this", t}}
	if r.base != "" {
		parent := p.defs[r.base+".constructor"]
		if parent.access == "private" {
			r.at.Fail("private base constructor")
		}
		for _, arg := range parent.params[1:] {
			d.params = append(d.params, field{"", arg.t})
		}
	}
	d.params = append(d.params, r.fields[len(p.records[r.base].fields):]...)
	for i := 1; i < len(d.params); i++ {
		d.params[i].name = fmt.Sprintf("$arg%d", i)
	}
	p.defs[key] = d
}

func firstSuper(body syntax.Block) (syntax.Call, bool) {
	if len(body) == 0 {
		return syntax.Call{}, false
	}
	first, ok := body[0].(syntax.Evaluate)
	if !ok || first.Launch {
		return syntax.Call{}, false
	}
	call, ok := first.Value.(syntax.Call)
	if !ok {
		return syntax.Call{}, false
	}
	id, ok := call.Target.(syntax.Name)
	return call, ok && id.Text == "super"
}

func (b *builder) initialize(d decl) syntax.Block {
	b.initialized = make(map[string]bool)
	r := b.records[d.owner]
	body := d.body
	first := 1
	if r.base != "" {
		key := r.base + ".constructor"
		parent := b.defs[key]
		b.requireAccess(r.base, parent.access, "base constructor")
		args := []int{b.vars["this"]}
		if d.synthetic {
			for first < len(parent.params) {
				args = append(args, first)
				first++
			}
		} else if call, ok := firstSuper(body); ok {
			if call.New || len(call.Types) > 0 {
				call.At().Fail("invalid super call")
			}
			args = append(args, b.arguments(call.Args, parent.params[1:])...)
			body = body[1:]
		} else if len(parent.params) > 1 {
			b.bad("constructor must start with super(...)")
		}
		b.value("void", op{k: "call", name: key, args: args})
		for _, f := range b.records[r.base].fields {
			b.initialized[f.name] = true
		}
	}
	if d.synthetic {
		for i := len(b.records[r.base].fields); i < len(r.fields); i++ {
			f := r.fields[i]
			b.emit(op{k: "set", a: b.vars["this"], b: first, name: f.name, imm: uint64(i)})
			b.initialized[f.name] = true
			first++
		}
	}
	return body
}

func (b *builder) checkReceiverUse() {
	if b.initialized != nil {
		b.checkInitialized()
		b.bad("this cannot escape a constructor")
	}
}
func (b *builder) baseCall(member syntax.Member, x syntax.Call, types []string, h string, launch bool) int {
	base := b.records[b.owner].base
	if base == "" || member.Optional || launch || member.Field == "constructor" {
		b.bad("invalid super method call")
	}
	b.checkReceiverUse()
	key := b.method(base, member.Field)
	d, ok := b.defs[key]
	if !ok {
		b.bad("unknown base method " + member.Field)
	}
	b.requireAccess(d.owner, d.access, member.Field)
	v, ok := b.vars["this"]
	if !ok {
		b.bad("super requires this")
	}
	d.params = d.params[1:]
	args, types, result := b.inferCall(key, d, x.Args, types, h)
	return b.value(result, op{k: "call", args: append([]int{v}, args...), name: b.build(key, types)})
}
