package main

import (
	"maps"
	"strings"
	"tygo/internal/syntax"
)

func (b *builder) destructure(p syntax.Pattern, v int, constant bool) {
	if p.Name == "{}" {
		if b.records[b.underlying(b.types[v])].kind == "" {
			p.Fail("destructuring requires a record")
		}
		seen := map[string]bool{}
		for _, f := range p.Fields {
			if seen[f.Key] {
				p.Fail("duplicate pattern field " + f.Key)
			}
			seen[f.Key] = true
			b.destructure(f.Value, b.readMember(v, f.Key), constant)
		}
		return
	}
	if p.Inner != nil || syntax.IsReserved(p.Name) {
		p.Fail("expected binding")
	}
	b.bind(p.Name, v)
	b.constants[v] = constant
}

type constructor struct{ name, payload string }

func alternatives(t string) []constructor {
	switch {
	case t == "bool":
		return []constructor{{"true", ""}, {"false", ""}}
	case is(t, "Option"):
		return []constructor{{"Some", inner(t)}, {"None", ""}}
	case is(t, "Result"):
		a, e := parts(t)
		return []constructor{{"Ok", a}, {"Err", e}}
	case is(t, "Union"):
		a, b := parts(t)
		return []constructor{{"Left", a}, {"Right", b}}
	}
	return nil
}
func recordPattern(p syntax.Pattern) bool {
	for p.Inner != nil {
		p = *p.Inner
	}
	return p.Name == "{}"
}

type patternCompiler struct {
	*builder
	view     int
	tests    []testPath
	failures []int
}

func (b *patternCompiler) emitPattern(p syntax.Pattern, v int, path string) {
	t := b.types[v]
	if p.As.Name != "" {
		p = b.typedPattern(p, t)
	}
	if p.Name == "_" && p.Inner == nil {
		return
	}
	if p.Name == "{}" {
		if b.records[b.underlying(t)].kind == "" {
			p.Fail("record pattern requires a record")
		}
		names := map[string]bool{}
		for _, f := range p.Fields {
			if names[f.Key] {
				p.Fail("duplicate pattern field " + f.Key)
			}
			names[f.Key] = true
			index, typ := b.field(t, f.Key)
			next := path + "/" + f.Key
			field := b.value(typ, op{k: "project", a: v, b: b.view, name: next, imm: uint64(index)})
			b.emitPattern(f.Value, field, next)
		}
		return
	}
	if p.Inner == nil && !syntax.IsReserved(p.Name) {
		copy := b.slot(t)
		b.move(copy, v)
		b.destructure(p, copy, false)
		return
	}
	for side, arm := range alternatives(t) {
		if arm.name != p.Name {
			continue
		}
		if arm.payload == "" && p.Inner != nil {
			p.Fail("unexpected payload for " + p.Name)
		}
		if arm.payload != "" && p.Inner == nil {
			p.Fail("missing payload for " + p.Name)
		}
		b.tests = append(b.tests, testPath{path, side})
		var flag int
		if t == "bool" {
			expected := b.value("bool", op{k: "const", imm: boolean(p.Name == "true").bits})
			flag = b.value("bool", op{k: "==", a: v, b: expected})
		} else {
			flag = b.value("bool", op{k: "tag", a: v, name: p.Name})
		}
		b.failures = append(b.failures, b.emit(op{k: "jz", a: flag}))
		if p.Inner != nil {
			value := b.value(arm.payload, op{k: "payload", a: v, name: p.Name})
			b.emitPattern(*p.Inner, value, path+"/#"+p.Name)
		}
		return
	}
	p.Fail("invalid pattern " + p.Name + " for " + t)
}
func projectionField(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }
func (b *builder) armValue(body syntax.Expr, h string, result *int) int {
	v := b.expr(body, h)
	if *result < 0 {
		t := b.types[v]
		if h != "" && (is(h, "Union") || b.assignable(t, h)) {
			t = h
		}
		*result = b.slot(t)
	}
	b.move(*result, v)
	return b.emit(op{k: "jmp"})
}
func (b *builder) match(x syntax.Match, h string) int {
	v := b.expr(x.Subject, "")
	t := b.types[v]
	if t == "void" {
		b.bad("cannot match void")
	}
	var done coverage
	view := -1
	for _, arm := range x.Arms {
		if recordPattern(arm.Pattern) {
			view = b.value("$pattern", op{k: "view"})
			break
		}
	}
	result := -1
	var ends []int
	for _, arm := range x.Arms {
		old := b.vars
		b.vars = maps.Clone(old)
		pat := patternCompiler{builder: b, view: view}
		pat.emitPattern(arm.Pattern, v, "")
		if !done.add(pat.tests, arm.Guard != nil) {
			arm.Pattern.Fail("unreachable pattern")
		}
		failures := pat.failures
		if arm.Guard != nil {
			c := b.expr(arm.Guard, "bool")
			b.want(c, "bool")
			failures = append(failures, b.emit(op{k: "jz", a: c}))
		}
		ends = append(ends, b.armValue(arm.Body, h, &result))
		h = b.types[result]
		for _, i := range failures {
			b.ops[i].d = len(b.ops)
		}
		b.vars = old
	}
	if done.root != complete {
		b.bad("non-exhaustive match")
	}
	b.emit(op{k: "unreachable"})
	for _, i := range ends {
		b.ops[i].d = len(b.ops)
	}
	return result
}
