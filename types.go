package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"tygo/internal/syntax"
)

func integer(t string) bool {
	switch t {
	case "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64":
		return true
	}
	return false
}
func floating(t string) bool { return t == "f32" || t == "f64" }
func primitive(t string) bool {
	switch t {
	case "string", "bool", "Atomic", "Mutex", "number":
		return true
	}
	arity, ok := libraryTypes[t]
	return ok && arity == 0 || integer(t) || floating(t)
}
func builtinArity(t string) int {
	switch t {
	case "Fn":
		return -1
	case "Array", "Channel", "Option":
		return 1
	case "Result", "Union":
		return 2
	}
	return libraryTypes[t]
}
func (p *program) managed(t string) bool {
	return !integer(t) && !floating(t) && t != "bool" && t != "void"
}
func is(t, name string) bool { return strings.HasPrefix(t, name+"<") }
func inner(t string) string  { return t[strings.IndexByte(t, '<')+1 : len(t)-1] }
func typeArgs(t string) []string {
	if !strings.Contains(t, "<") {
		return nil
	}
	s := inner(t)
	var args []string
	start, depth := 0, 0
	for i, c := range s {
		switch c {
		case '<':
			depth++
		case '>':
			depth--
		case ',':
			if depth == 0 {
				args = append(args, s[start:i])
				start = i + 1
			}
		}
	}
	return append(args, s[start:])
}
func typeName(t string) string        { name, _, _ := strings.Cut(t, "<"); return name }
func parts(t string) (string, string) { args := typeArgs(t); return args[0], args[1] }

const maxTypeBytes = 16384

func typeKey(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + "<" + strings.Join(args, ",") + ">"
}

func checkedTypeKey(name string, args []string, at syntax.Pos) string {
	n := len(name)
	if len(args) != 0 {
		n += len(args) + 1
	}
	for _, s := range args {
		n += len(s)
	}
	if n > maxTypeBytes {
		at.Fail("type size limit")
	}
	return typeKey(name, args)
}
func (p *program) resolveType(mod string, t syntax.Type, sub map[string]string) string {
	if t.Name == "" {
		t.Fail("missing type")
	}
	if x := sub[t.Name]; x != "" {
		if len(t.Args) != 0 {
			t.Fail("type parameter does not take arguments")
		}
		return x
	}
	if t.Name == "void" {
		t.Fail("void is not a value type")
	}
	if primitive(t.Name) {
		if len(t.Args) != 0 {
			t.Fail("unexpected type argument for " + t.Name)
		}
		return t.Name
	}
	args := make([]string, len(t.Args))
	for i, x := range t.Args {
		if t.Name == "Fn" && i == len(t.Args)-1 && x.Name == "void" && len(x.Args) == 0 {
			args[i] = "void"
		} else {
			args[i] = p.resolveType(mod, x, sub)
		}
	}
	if arity := builtinArity(t.Name); arity != 0 {
		if len(args) == 0 || arity > 0 && len(args) != arity {
			t.Fail("wrong type argument count for " + t.Name)
		}
		if t.Name == "Map" && !validKey(args[0]) {
			t.Fail("invalid map key " + args[0])
		}
		return checkedTypeKey(t.Name, args, t.Pos)
	}
	key := p.resolveName(mod, t.Name, t.Pos)
	if _, ok := p.aliases[key]; ok {
		return p.instantiateAlias(key, args, t.Pos)
	}
	return p.instantiateRecord(key, args, t.Pos)
}
func substitute(t string, sub map[string]string, at syntax.Pos) string {
	if len(sub) == 0 {
		return t
	}
	if value, ok := sub[t]; ok {
		return value
	}
	if !strings.Contains(t, "<") {
		return t
	}
	args := typeArgs(t)
	for i, child := range args {
		args[i] = substitute(child, sub, at)
	}
	return checkedTypeKey(typeName(t), args, at)
}
func (p *program) sameSignature(a, b decl) bool {
	if len(a.generics) != len(b.generics) || len(a.params) != len(b.params) {
		return false
	}
	var sub map[string]string
	if len(a.generics) != 0 {
		sub = map[string]string{}
		for i, g := range a.generics {
			if !sameConstraint(substitute(p.constraints[g.t], sub, a.at), p.constraints[b.generics[i].t]) {
				return false
			}
			sub[g.t] = b.generics[i].t
		}
	}
	if substitute(a.ret, sub, a.at) != b.ret {
		return false
	}
	for i := 1; i < len(a.params); i++ {
		if substitute(a.params[i].t, sub, a.at) != b.params[i].t {
			return false
		}
	}
	return true
}
func (p *program) underlying(t string) string {
	if c := p.constraints[t]; c != "" && p.records[c].kind == "interface" {
		return c
	}
	return t
}
func (p *program) derived(t, parent string) bool {
	for t != "" {
		if t == parent {
			return true
		}
		t = p.records[t].base
	}
	return false
}
func (p *program) method(t, name string) string {
	for x := p.underlying(t); x != ""; x = p.records[x].base {
		key := x + "." + name
		if _, ok := p.defs[key]; ok {
			return key
		}
	}
	return ""
}
func (p *program) assignable(s, t string) bool {
	if s == t {
		return true
	}
	s = p.underlying(s)
	if p.derived(s, t) {
		return true
	}
	required, actual := p.records[t], p.records[s]
	if required.kind != "interface" || actual.kind == "" {
		return false
	}
	for _, f := range required.fields {
		if !slices.Contains(actual.fields, f) || actual.visibility[f.name].access != "public" {
			return false
		}
	}
	for key, d := range p.defs {
		if d.owner != t || !d.abstract {
			continue
		}
		name := strings.TrimPrefix(key, t+".")
		actual, found := p.defs[p.method(s, name)]
		if !found || actual.access != "public" || !p.sameSignature(d, actual) {
			return false
		}
	}
	return true
}
func (p *program) validateRecords() {
	visited := map[string]bool{}
	visiting := map[string]bool{}
	var validate func(string)
	validate = func(t string) {
		if visited[t] {
			return
		}
		r := p.records[t]
		if visiting[t] {
			r.at.Fail("recursive value type " + t)
		}
		visiting[t] = true
		if r.kind == "struct" {
			for _, f := range r.fields {
				if p.records[f.t].kind == "struct" {
					validate(f.t)
				}
			}
		}
		delete(visiting, t)
		visited[t] = true
		for _, constraint := range r.implements {
			if p.records[constraint].kind != "interface" || !p.assignable(t, constraint) {
				r.at.Fail(t + " does not implement " + constraint)
			}
		}
	}
	for _, t := range slices.Sorted(maps.Keys(p.records)) {
		validate(t)
	}
	for name, d := range p.defs {
		if d.owner != "" && strings.HasPrefix(name, d.owner+".set#") {
			getter := p.method(d.owner, "get#"+strings.TrimPrefix(name, d.owner+".set#"))
			if getter != "" && p.defs[getter].ret != d.params[1].t {
				d.at.Fail("property accessor type mismatch")
			}
		}
	}
}
func (p *program) specialize(t string, sub map[string]string, at syntax.Pos) string {
	if newType, ok := sub[t]; ok {
		return newType
	}
	if len(sub) == 0 || !strings.Contains(t, "<") {
		return t
	}
	args := typeArgs(t)
	for i, a := range args {
		args[i] = p.specialize(a, sub, at)
	}
	name := typeName(t)
	if builtinArity(name) == 0 {
		return p.instantiateRecord(name, args, at)
	}
	if name == "Map" && !validKey(args[0]) {
		at.Fail("invalid map key " + args[0])
	}
	return checkedTypeKey(name, args, at)
}
func inference(formal, actual string, types map[string]string) {
	if _, param := types[formal]; param {
		if types[formal] == "" {
			types[formal] = actual
		}
		return
	}
	if typeName(formal) != typeName(actual) {
		return
	}
	a, b := typeArgs(formal), typeArgs(actual)
	if len(a) != len(b) {
		return
	}
	for i := range a {
		inference(a[i], b[i], types)
	}
}
func (p *program) inferConstraints(d decl, bindings map[string]string) {
	for i := len(d.generics) - 1; i > 0; i-- {
		param := d.generics[i].t
		constraint := p.constraints[param]
		if constraint == "" || bindings[param] == "" || !unresolved(constraint, bindings) {
			continue
		}
		actual := p.underlying(bindings[param])
		inference(constraint, actual, bindings)
		for _, required := range p.records[constraint].fields {
			for _, provided := range p.records[actual].fields {
				if required.name == provided.name {
					inference(required.t, provided.t, bindings)
					break
				}
			}
		}
		if !unresolved(constraint, bindings) {
			continue
		}
		for _, key := range slices.Sorted(maps.Keys(p.defs)) {
			method := p.defs[key]
			if method.owner != constraint || !method.abstract || len(method.generics) != 0 {
				continue
			}
			impl, ok := p.defs[p.method(actual, strings.TrimPrefix(key, constraint+"."))]
			if !ok || len(impl.generics) != 0 || len(impl.params) != len(method.params) {
				continue
			}
			inference(method.ret, impl.ret, bindings)
			for j := 1; j < len(method.params); j++ {
				inference(method.params[j].t, impl.params[j].t, bindings)
			}
		}
	}
}
func (p *program) checkBindings(d decl, args []string, at syntax.Pos) map[string]string {
	return p.bindTypes(d, args, at, true)
}
func (p *program) bindTypes(d decl, args []string, at syntax.Pos, instantiate bool) map[string]string {
	if len(d.generics) != len(args) {
		at.Fail(fmt.Sprintf("expected %d type arguments, got %d", len(d.generics), len(args)))
	}
	sub := map[string]string{}
	for i, g := range d.generics {
		if args[i] == "" {
			at.Fail("cannot infer type argument " + g.name)
		}
		if args[i] == "void" {
			at.Fail("void is not a value type")
		}
		if constraint := p.constraints[g.t]; constraint != "" {
			if instantiate {
				constraint = p.specialize(constraint, sub, at)
			} else {
				constraint = substitute(constraint, sub, at)
			}
			p.requireConstraint(args[i], constraint, at)
		}
		sub[g.t] = args[i]
	}
	return sub
}

func validKey(t string) bool {
	return integer(t) || t == "string" || t == "bool" || strings.HasPrefix(t, "$")
}
