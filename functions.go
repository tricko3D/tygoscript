package main

import (
	"fmt"
	"maps"
	"slices"
	"tygo/internal/syntax"
)

type closure struct {
	name string
	env  []val
}

func (b *builder) lambda(f syntax.Function, h string) int {
	key := fmt.Sprintf("%s$%d", b.name, len(b.ops))
	scope := maps.Clone(b.scope)
	var types []string
	if is(h, "Fn") {
		types = typeArgs(h)
		if len(types) != len(f.Params)+1 {
			b.bad("closure parameter count mismatch")
		}
		if result := types[len(types)-1]; f.Result.Name == "" && result != "" {
			if result == "void" {
				f.Result = syntax.Type{Pos: f.Pos, Name: "void"}
			} else {
				f.Result = syntax.Type{Pos: f.Pos, Name: "$return"}
				scope["$return"] = result
			}
		}
	}
	f.Params = slices.Clone(f.Params)
	for i, param := range f.Params {
		if param.Type.Name != "" {
			continue
		}
		if len(types) == 0 || types[i] == "" {
			param.Fail("cannot infer parameter type for " + param.Name)
		}
		id := fmt.Sprintf("$arg%d", i)
		scope[id] = types[i]
		f.Params[i].Type = syntax.Type{Pos: param.Pos, Name: id}
	}
	return b.capture(f, key, scope)
}
func (b *builder) functionValue(key string, d decl, h string) int {
	var formal []string
	for _, p := range d.params {
		formal = append(formal, p.t)
	}
	signature := checkedTypeKey("Fn", append(formal, d.ret), b.at)
	if len(d.generics) == 0 {
		return b.value(signature, op{k: "closure", name: key})
	}
	sub := map[string]string{}
	for _, g := range d.generics {
		sub[g.t] = ""
	}
	inference(signature, h, sub)
	b.inferConstraints(d, sub)
	var types []string
	for _, g := range d.generics {
		types = append(types, sub[g.t])
	}
	b.checkBindings(d, types, b.at)
	target := b.build(key, types)
	return b.value(b.specialize(signature, sub, b.at), op{k: "closure", name: target})
}
func (b *builder) capture(f syntax.Function, key string, scope map[string]string) int {
	d := b.signature(key, b.module, "", f, scope)
	d.owner = b.owner
	var args []string
	for _, p := range d.params {
		args = append(args, p.t)
	}
	var slots []int
	var captures []field
	names := f.FreeNames()
	d.captures = make(map[string]bool)
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if slot, ok := b.vars[name]; ok {
			if name == "this" {
				b.checkReceiverUse()
			}
			d.captures[name] = b.constants[slot]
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
	return b.value(checkedTypeKey("Fn", append(args, result), b.at), op{k: "closure", name: key, args: slots})
}
func (b *builder) arguments(xs []syntax.Expr, expected []field) []int {
	if len(xs) != len(expected) {
		b.bad(fmt.Sprintf("expected %d arguments, got %d", len(expected), len(xs)))
	}
	args := make([]int, len(xs))
	for i, x := range xs {
		args[i] = b.argument(x, expected[i].t, i+1 < len(xs))
		args[i] = b.fit(args[i], expected[i].t)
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
	if x.Optional {
		if launch || x.New || len(typeArgs) != 0 {
			b.bad("invalid optional invocation")
		}
		v := b.expr(x.Target, "")
		return b.chain(v, func(v int) int { return b.apply(v, x.Args, false) })
	}
	n, plain := x.Target.(syntax.Name)
	if !plain {
		if member, ok := x.Target.(syntax.Member); ok {
			if n, ok := member.Object.(syntax.Name); ok && n.Text == "super" {
				return b.baseCall(member, x, typeArgs, h, launch)
			}
			if member.Optional {
				v := b.expr(member.Object, "")
				if launch {
					b.bad("optional launch is not supported")
				}
				return b.chain(v, func(v int) int { return b.dispatch(v, member.Field, x.Args, typeArgs, "", false) })
			}
			v, commit := b.methodReceiver(member.Object)
			result := b.dispatch(v, member.Field, x.Args, typeArgs, h, launch)
			if !launch && commit != nil && b.valueReceiver(b.types[v]) {
				b.commitReceiver(v, commit)
			}
			return result
		}
		if len(typeArgs) != 0 {
			b.bad("unexpected type arguments")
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
	key := b.resolveName(b.module, name, n.At())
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
	return b.builtin(name, typeArgs, x.Args, h)
}

func (b *builder) inferCall(name string, d decl, xs []syntax.Expr, types []string, h string) ([]int, []string, string) {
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
	var contextual map[string]string
	if len(d.generics) > 0 && h != "" {
		contextual = maps.Clone(bindings)
		inference(d.ret, h, contextual)
	}
	args := make([]int, len(xs))
	for i, x := range xs {
		formal := d.params[i].t
		hint := ""
		if !unresolved(formal, bindings) {
			hint = b.specialize(formal, bindings, b.at)
		} else if contextual != nil && !unresolved(formal, contextual) {
			hint = b.specialize(formal, contextual, b.at)
		}
		if hint == "" && is(formal, "Fn") {
			hints := typeArgs(formal)
			for j, t := range hints {
				if unresolved(t, bindings) {
					hints[j] = ""
				} else {
					hints[j] = b.specialize(t, bindings, b.at)
				}
			}
			hint = checkedTypeKey("Fn", hints, b.at)
		}
		args[i] = b.argument(x, hint, i+1 < len(xs))
		actual := b.types[args[i]]
		if actual == "void" {
			b.bad("void argument")
		}
		inference(formal, actual, bindings)
		b.inferConstraints(d, bindings)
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
		args[i] = b.fit(args[i], b.specialize(p.t, bindings, b.at))
	}
	return args, types, b.specialize(d.ret, bindings, b.at)
}

func (b *builder) callFunction(name string, d decl, xs []syntax.Expr, types []string, h string, launch bool) int {
	args, types, result := b.inferCall(name, d, xs, types, h)
	key := b.build(name, types)
	k := "call"
	if d.native {
		k = "native"
	} else if d.intrinsic {
		k = "library"
	}
	if launch {
		if result != "void" {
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

func (b *builder) argument(x syntax.Expr, h string, snapshot bool) int {
	v := b.expr(x, h)
	if snapshot && b.valueReceiver(b.types[v]) {
		return b.value(b.types[v], op{k: "copy", a: v})
	}
	return v
}
