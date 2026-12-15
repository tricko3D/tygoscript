package main

import (
	"fmt"
	"maps"
	"strings"
	"tygo/internal/syntax"
)

type loopScope struct {
	breaks, continues []int
	updateFields      map[string]bool
}

func intersectFields(dst, src map[string]bool) {
	for field := range dst {
		if !src[field] {
			delete(dst, field)
		}
	}
}

type builder struct {
	*program
	*fn
	at            syntax.Pos
	module, owner string
	scope         map[string]string
	vars          map[string]int
	captureCount  int
	constants     map[int]bool
	loop          *loopScope
	initialized   map[string]bool
}

func (b *builder) bad(msg string) { b.at.Fail(msg) }
func (b *builder) slot(t string) int {
	i := len(b.types)
	if i >= 4096 {
		b.bad("frame too large")
	}
	if t == "" {
		b.bad("cannot infer type")
	}
	if len(t) > maxTypeBytes {
		b.bad("type size limit")
	}
	b.types = append(b.types, t)
	return i
}
func (b *builder) emit(o op) int {
	b.ops = append(b.ops, o)
	b.locations = append(b.locations, b.at)
	return len(b.ops) - 1
}
func (b *builder) value(t string, o op) int { o.d = b.slot(t); b.emit(o); return o.d }
func (b *builder) bind(n string, v int) {
	if n == "_" {
		return
	}
	if old, ok := b.vars[n]; ok && old >= b.captureCount {
		b.bad("duplicate binding " + n)
	}
	b.vars[n] = v
}
func (b *builder) want(i int, t string) {
	s := b.types[i]
	if !b.assignable(s, t) {
		b.bad("expected " + t + ", got " + s)
	}
}
func (b *builder) move(d, a int) {
	a = b.fit(a, b.types[d])
	if b.types[d] == "void" {
		return
	}
	k := "mov"
	if b.managed(b.types[d]) {
		k = "copy"
	}
	b.emit(op{k: opcode(k), d: d, a: a})
}
func (b *builder) resolve(t syntax.Type) string { return b.resolveType(b.module, t, b.scope) }
func (p *program) build(n string, args []string) string {
	d, ok := p.defs[n]
	if !ok {
		panic("unknown function " + n)
	}
	key := checkedTypeKey(n, args, d.at)
	if p.funcs[key] != nil || d.abstract {
		return key
	}
	p.building++
	defer func() { p.building-- }()
	if len(p.funcs) >= 8192 || p.building > 256 {
		d.at.Fail("specialization limit")
	}
	sub := p.checkBindings(d, args, d.at)
	scope := maps.Clone(d.inherited)
	if scope == nil {
		scope = map[string]string{}
	}
	for i, g := range d.generics {
		scope[g.name] = args[i]
	}
	f := &fn{argumentsOfType: args, name: key, family: n, params: len(d.params), result: p.specialize(d.ret, sub, d.at)}
	p.funcs[key] = f
	b := builder{program: p, fn: f, at: d.at, module: d.module, owner: d.owner, scope: scope, vars: map[string]int{}, constants: map[int]bool{}}
	for _, a := range d.params {
		v := b.slot(p.specialize(a.t, sub, d.at))
		b.bind(a.name, v)
		if a.name == "this" || d.captures[a.name] {
			b.constants[v] = true
		}
	}
	b.captureCount = len(d.captures)
	if d.native || d.intrinsic {
		b.service(d)
		return key
	}
	body := d.body
	if strings.HasSuffix(n, ".constructor") {
		body = b.initialize(d)
	}
	ends := b.block(body)
	if b.result == "" {
		b.result = "void"
	}
	if b.result != "void" && !ends {
		b.bad("missing return in " + n)
	}
	if !ends {
		b.checkInitialized()
		b.emit(op{k: "return", a: -1})
	}
	return key
}
func (b *builder) checkInitialized() {
	if b.initialized == nil {
		return
	}
	for _, f := range b.records[b.owner].fields {
		if !b.initialized[f.name] {
			b.bad("uninitialized field " + f.name)
		}
	}
}
func (b *builder) block(body syntax.Block) bool {
	old := b.vars
	b.vars = maps.Clone(old)
	defer func() { b.vars = old }()
	done := false
	for _, s := range body {
		if done {
			s.At().Fail("unreachable statement")
		}
		done = b.statement(s)
	}
	return done
}
func (b *builder) statement(stmt syntax.Stmt) bool {
	saved := b.at
	b.at = stmt.At()
	defer func() { b.at = saved }()
	switch s := stmt.(type) {
	case syntax.Let:
		expected := ""
		if s.Type.Name != "" {
			expected = b.resolve(s.Type)
		}
		a := b.expr(s.Value, expected)
		if expected == "" {
			expected = b.types[a]
		}
		if expected == "void" {
			b.bad("void binding")
		}
		d := b.slot(expected)
		b.move(d, a)
		b.destructure(s.Pattern, d, s.Constant)
	case syntax.Assign:
		b.assignment(s)
	case syntax.Return:
		a := -1
		if s.Value == nil {
			if b.result == "" {
				b.result = "void"
			}
			if b.result != "void" {
				b.bad("missing return value")
			}
		} else {
			if b.result == "void" && !s.Implicit {
				b.bad("void function cannot return a value")
			}
			a = b.expr(s.Value, b.result)
			if b.result == "" {
				b.result = b.types[a]
			}
			a = b.fit(a, b.result)
			if b.result == "void" {
				if !s.Implicit {
					b.bad("cannot return a void expression")
				}
				a = -1
			}
		}
		b.checkInitialized()
		b.emit(op{k: "return", a: a})
		return true
	case syntax.If:
		c := b.expr(s.Condition, "bool")
		b.want(c, "bool")
		j := b.emit(op{k: "jz", a: c})
		before := maps.Clone(b.initialized)
		left := b.block(s.Then)
		yes := b.initialized
		b.initialized = before
		end := -1
		if !left && s.Else != nil {
			end = b.emit(op{k: "jmp"})
		}
		b.ops[j].d = len(b.ops)
		right := b.block(s.Else)
		if end >= 0 {
			b.ops[end].d = len(b.ops)
		}
		if right {
			b.initialized = yes
		} else if !left {
			intersectFields(b.initialized, yes)
		}
		return left && right
	case syntax.Loop:
		b.compileLoop(s)
	case syntax.Jump:
		if b.loop == nil {
			b.bad("loop control outside loop")
		}
		j := b.emit(op{k: "jmp"})
		if s.Break {
			b.loop.breaks = append(b.loop.breaks, j)
		} else {
			if b.loop.updateFields == nil {
				b.loop.updateFields = maps.Clone(b.initialized)
			} else {
				intersectFields(b.loop.updateFields, b.initialized)
			}
			b.loop.continues = append(b.loop.continues, j)
		}
		return true
	case syntax.Evaluate:
		if s.Launch {
			call, ok := s.Value.(syntax.Call)
			if !ok {
				b.bad("coro expects void function")
			}
			b.call(call, "", true)
		} else {
			b.expr(s.Value, "")
		}
	default:
		b.bad(fmt.Sprintf("unsupported statement %T", stmt))
	}
	return false
}
func (b *builder) compileLoop(s syntax.Loop) {
	old, vars := b.loop, b.vars
	b.vars = maps.Clone(vars)
	if s.Init != nil {
		b.statement(s.Init)
	}
	before := maps.Clone(b.initialized)
	b.loop = &loopScope{}
	start := len(b.ops)
	if s.Condition != nil {
		cond := b.expr(s.Condition, "bool")
		b.want(cond, "bool")
		b.loop.breaks = append(b.loop.breaks, b.emit(op{k: "jz", a: cond}))
	}
	terminated := b.block(s.Body)
	for _, pc := range b.loop.continues {
		b.ops[pc].d = len(b.ops)
	}
	if s.Update != nil {
		if _, ok := s.Update.(syntax.Let); ok {
			b.bad("loop update cannot declare a variable")
		}
		if fields := b.loop.updateFields; fields != nil {
			if !terminated {
				intersectFields(fields, b.initialized)
			}
			b.initialized = fields
		}
		b.statement(s.Update)
	}
	b.emit(op{k: "jmp", d: start})
	for _, pc := range b.loop.breaks {
		b.ops[pc].d = len(b.ops)
	}
	b.loop, b.vars, b.initialized = old, vars, before
}
