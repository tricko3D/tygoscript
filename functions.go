package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"tygo/internal/syntax"
)

type closure struct {
	name string
	env  []val
}

func (b *builder) lambda(f syntax.Function, h string) int {
	key := fmt.Sprintf("%s$%d", b.name, len(b.ops))
	if f.Result.Name == "" && is(h, "Fn") {
		ts := typeArgs(h)
		f.Result = syntax.Type{Pos: f.Pos, Name: "$return"}
		scope := maps.Clone(b.scope)
		scope["$return"] = ts[len(ts)-1]
		return b.capture(f, key, scope)
	}
	return b.capture(f, key, b.scope)
}
func (b *builder) capture(f syntax.Function, key string, scope map[string]string) int {
	d := b.signature(key, b.module, "", f, scope)
	d.owner = b.owner
	bound := map[string]bool{}
	var args []string
	for _, p := range d.params {
		bound[p.name] = true
		args = append(args, p.t)
	}
	var slots []int
	var captures []field
	names := syntax.References(f.Body)
	for _, name := range slices.Sorted(maps.Keys(b.vars)) {
		if !bound[name] && names[name] {
			if name == "this" {
				b.checkReceiverUse()
			}
			slot := b.vars[name]
			slots = append(slots, slot)
			captures = append(captures, field{name, b.types[slot]})
		}
	}
	d.params = append(captures, d.params...)
	b.defs[key] = d
	b.build(key, nil)
	result := b.funcs[key].result
	if result == "" {
		b.bad("cannot infer closure return type")
	}
	return b.value(typeKey("Fn", append(args, result)), op{k: "closure", name: key, args: slots})
}
func (b *builder) arguments(xs []syntax.Expr, expected []field) []int {
	if len(xs) != len(expected) {
		b.bad(fmt.Sprintf("expected %d arguments, got %d", len(expected), len(xs)))
	}
	args := make([]int, len(xs))
	for i, x := range xs {
		args[i] = b.expr(x, expected[i].t)
		b.want(args[i], expected[i].t)
	}
	return args
}
func (b *builder) apply(slot int, xs []syntax.Expr, launch bool) int {
	t := b.types[slot]
	if !is(t, "Fn") {
		b.bad("not callable")
	}
	params := typeArgs(t)
	result := params[len(params)-1]
	var expected []field
	for _, p := range params[:len(params)-1] {
		expected = append(expected, field{"", p})
	}
	args := b.arguments(xs, expected)
	k := "apply"
	if launch {
		if result != "void" {
			b.bad("coro expects void function")
		}
		k = "spawnClosure"
	}
	return b.value(result, op{k: opcode(k), a: slot, args: args})
}

func (b *builder) call(x syntax.Call, h string, launch bool) int {
	typeArgs := make([]string, len(x.Types))
	for i, t := range x.Types {
		typeArgs[i] = b.resolve(t)
	}
	n, plain := x.Target.(syntax.Name)
	if !plain {
		if len(typeArgs) != 0 {
			b.bad("unexpected type arguments")
		}
		if member, ok := x.Target.(syntax.Member); ok {
			if n, ok := member.Object.(syntax.Name); ok && n.Text == "super" {
				return b.baseCall(member, x, launch)
			}
			v := b.expr(member.Object, "")
			if member.Optional {
				if launch {
					b.bad("optional launch is not supported")
				}
				return b.chain(v, func(v int) int { return b.dispatch(v, member.Field, x.Args, false) })
			}
			return b.dispatch(v, member.Field, x.Args, launch)
		}
		return b.apply(b.expr(x.Target, ""), x.Args, launch)
	}
	name := n.Text
	if name == "super" {
		b.bad("super(...) must be the first statement of a derived constructor")
	}
	if v, ok := b.vars[name]; ok {
		if x.New || len(typeArgs) != 0 {
			b.bad("invalid function value invocation")
		}
		return b.apply(v, x.Args, launch)
	}
	key := b.resolveName(b.module, name)
	if _, ok := b.templates[key]; ok {
		if launch {
			b.bad("coro expects void function")
		}
		t := b.instantiateRecord(key, typeArgs, b.at)
		r := b.records[t]
		if r.kind == "interface" {
			b.bad("cannot construct interface")
		}
		expected := r.fields
		if constructor, ok := b.defs[t+".constructor"]; ok {
			b.requireAccess(t, constructor.access, "constructor")
			expected = constructor.params[1:]
		}
		return b.value(t, op{k: "record", args: b.arguments(x.Args, expected)})
	}
	if x.New {
		b.bad("new requires a record type")
	}
	if d, ok := b.defs[key]; ok {
		return b.callFunction(key, d, x.Args, typeArgs, h, launch)
	}
	if launch {
		b.bad("coro expects void function")
	}
	if strings.HasPrefix(key, "@") {
		name = key[1:]
	}
	return b.builtin(name, typeArgs, x.Args, h)
}

func (b *builder) callFunction(name string, d decl, xs []syntax.Expr, types []string, h string, launch bool) int {
	if len(xs) != len(d.params) {
		b.bad(fmt.Sprintf("%s expects %d arguments", name, len(d.params)))
	}
	if len(types) > 0 && len(types) != len(d.generics) {
		b.bad("wrong type argument count for " + name)
	}
	bindings := map[string]string{}
	for i, g := range d.generics {
		bindings[g.t] = ""
		if len(types) > 0 {
			bindings[g.t] = types[i]
		}
	}
	args := make([]int, len(xs))
	for i, x := range xs {
		formal := d.params[i].t
		hint := ""
		if !unresolved(formal, bindings) {
			hint = b.specialize(formal, bindings, b.at)
		}
		args[i] = b.expr(x, hint)
		actual := b.types[args[i]]
		if actual == "void" {
			b.bad("void argument")
		}
		inference(formal, actual, bindings)
	}
	if h != "" {
		inference(d.ret, h, bindings)
	}
	if len(types) == 0 {
		for _, g := range d.generics {
			types = append(types, bindings[g.t])
		}
	}
	b.checkBindings(d, types, b.at)
	for i, p := range d.params {
		b.want(args[i], b.specialize(p.t, bindings, b.at))
	}
	result := b.specialize(d.ret, bindings, b.at)
	key := b.build(name, types)
	k := "call"
	if d.native {
		k = "native"
	}
	if launch {
		if result != "void" || d.native {
			b.bad("coro expects void function")
		}
		k = "spawn"
	}
	return b.value(result, op{k: opcode(k), name: key, args: args})
}
func unresolved(typ string, bindings map[string]string) bool {
	if value, ok := bindings[typ]; ok {
		return value == ""
	}
	for _, child := range typeArgs(typ) {
		if unresolved(child, bindings) {
			return true
		}
	}
	return false
}
