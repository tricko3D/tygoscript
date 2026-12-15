package main

import "tygo/internal/syntax"

func (b *builder) requireAccess(owner, access, name string) {
	if access == "private" && owner != b.owner {
		b.bad("private member " + name)
	}
	if access == "protected" && !b.derived(b.owner, owner) {
		b.bad("protected member " + name)
	}
}
func (b *builder) field(t, name string) (int, string) {
	r := b.records[b.underlying(t)]
	for i, f := range r.fields {
		if f.name == name {
			rule := r.visibility[name]
			b.requireAccess(rule.owner, rule.access, name)
			return i, f.t
		}
	}
	b.bad("unknown field " + name + " on " + t)
	return 0, ""
}
func (b *builder) receiver(x syntax.Expr, field string, writing bool) int {
	if id, ok := x.(syntax.Name); ok && id.Text == "this" && b.initialized != nil {
		if !writing && !b.initialized[field] {
			b.bad("uninitialized field " + field)
		}
		return b.vars["this"]
	}
	return b.expr(x, "")
}
func (b *builder) readMember(v int, name string) int {
	t := b.types[v]
	if b.method(t, "get#"+name) != "" {
		return b.dispatch(v, "get#"+name, nil, nil, "", false)
	}
	j, typ := b.field(t, name)
	return b.value(typ, op{k: "get", a: v, name: name, imm: uint64(j)})
}
func (b *builder) dispatch(v int, name string, xs []syntax.Expr, types []string, h string, launch bool) int {
	if name == "constructor" {
		b.bad("constructor is automatic")
	}
	key := b.method(b.types[v], name)
	if key == "" {
		if _, ok := b.records[b.underlying(b.types[v])].visibility[name]; ok && len(types) == 0 {
			return b.apply(b.readMember(v, name), xs, launch)
		}
		b.bad("unknown method " + name)
	}
	d := b.defs[key]
	b.requireAccess(d.owner, d.access, name)
	d.params = d.params[1:]
	args, types, result := b.inferCall(name, d, xs, types, h)
	args = append([]int{v}, args...)
	k := "method"
	if launch {
		if result != "void" {
			b.bad("coro expects void function")
		}
		k = "spawnMethod"
	}
	return b.value(result, op{k: opcode(k), a: v, name: name, args: args, typeArgs: types})
}
func (b *builder) index(v int, key syntax.Expr) int {
	if !sequence(b.types[v]) {
		b.bad("expected Array")
	}
	i := b.expr(key, "i64")
	b.want(i, "i64")
	return b.value(inner(b.types[v]), op{k: "at", a: v, b: i, args: []int{v, i}})
}

type place struct {
	typ   string
	read  func() int
	write func(int)
}

func (b *builder) place(x syntax.Expr) place {
	switch a := x.(type) {
	case syntax.Name:
		v, ok := b.vars[a.Text]
		if !ok {
			b.bad("unknown binding " + a.Text)
		}
		return place{b.types[v], func() int { return v }, func(value int) {
			if b.constants[v] {
				b.bad("assignment to constant " + a.Text)
			}
			b.move(v, value)
		}}
	case syntax.Index:
		if a.Optional {
			b.bad("optional assignment is not allowed")
		}
		v := b.expr(a.Object, "")
		if !sequence(b.types[v]) {
			b.bad("expected Array")
		}
		i := b.expr(a.Key, "i64")
		b.want(i, "i64")
		t := inner(b.types[v])
		return place{t, func() int { return b.value(t, op{k: "at", a: v, b: i, args: []int{v, i}}) }, func(value int) { b.value("void", op{k: "put", a: v, b: i, args: []int{v, i, value}}) }}
	case syntax.Member:
		if a.Optional {
			b.bad("optional assignment is not allowed")
		}
		var outer *place
		var v int
		if _, isName := a.Object.(syntax.Name); isName {
			v = b.receiver(a.Object, a.Field, true)
		} else {
			parent := b.place(a.Object)
			outer = &parent
			v = parent.read()
		}
		t := b.types[v]
		if k := b.method(t, "set#"+a.Field); k != "" {
			d := b.defs[k]
			b.requireAccess(d.owner, d.access, a.Field)
			if b.initialized != nil && b.vars["this"] == v {
				b.checkReceiverUse()
			}
			return place{d.params[1].t, func() int { return b.readMember(v, a.Field) }, func(value int) {
				b.value("void", op{k: "method", a: v, name: "set#" + a.Field, args: []int{v, value}})
				if outer != nil && b.valueReceiver(t) {
					b.commitReceiver(v, func() { outer.write(v) })
				}
			}}
		}
		j, typ := b.field(t, a.Field)
		return place{typ, func() int {
			if b.initialized != nil && b.vars["this"] == v && !b.initialized[a.Field] {
				b.bad("uninitialized field " + a.Field)
			}
			return b.readMember(v, a.Field)
		}, func(value int) {
			b.emit(op{k: "set", a: v, b: value, name: a.Field, imm: uint64(j)})
			if b.initialized != nil && v == b.vars["this"] {
				b.initialized[a.Field] = true
			}
			if outer != nil && (b.records[t].kind == "struct" || b.records[t].kind == "interface") {
				outer.write(v)
			}
		}}
	default:
		b.bad("expected an assignable location")
	}
	return place{}
}
func (m *program) member(x *obj, o op) int {
	i := int(o.imm)
	fields := m.records[x.kind].fields
	if i >= len(fields) || fields[i].name != o.name {
		for j, f := range fields {
			if f.name == o.name {
				return j
			}
		}
		panic("missing member " + o.name)
	}
	return i
}
func (x *obj) get(index int) val {
	if !x.value {
		x.mu.RLock()
		defer x.mu.RUnlock()
	}
	return x.fields[index].clone()
}
func (x *obj) set(index int, v val) {
	if !x.value {
		x.mu.Lock()
		defer x.mu.Unlock()
	}
	if x.value {
		x.changed = true
	}
	x.fields[index] = v.clone()
}

func (p *program) valueReceiver(t string) bool {
	switch p.records[p.underlying(t)].kind {
	case "struct", "interface":
		return true
	}
	return false
}

func (b *builder) methodReceiver(node syntax.Expr) (int, func()) {
	switch loc := node.(type) {
	case syntax.Index:
		if loc.Optional {
			break
		}
		index := b.place(loc)
		v := index.read()
		return v, func() { index.write(v) }
	case syntax.Member:
		if loc.Optional {
			break
		}
		var owner int
		var commit func()
		if _, ok := loc.Object.(syntax.Name); ok {
			owner = b.receiver(loc.Object, loc.Field, false)
		} else {
			owner, commit = b.methodReceiver(loc.Object)
		}
		v := b.readMember(owner, loc.Field)
		t := b.types[owner]
		if b.method(t, "get#"+loc.Field) != "" {
			return v, nil
		}
		index, _ := b.field(t, loc.Field)
		return v, func() {
			b.emit(op{k: "set", a: owner, b: v, name: loc.Field, imm: uint64(index)})
			if commit != nil && b.valueReceiver(t) {
				b.commitReceiver(owner, commit)
			}
		}
	}
	return b.expr(node, ""), nil
}
func (b *builder) commitReceiver(v int, commit func()) {
	changed := b.value("bool", op{k: "changed", a: v})
	skip := b.emit(op{k: "jz", a: changed})
	commit()
	b.ops[skip].d = len(b.ops)
}
