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
	return integer(t) || floating(t)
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
	return 0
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
func typeKey(name string, args []string) string {
	if len(args) == 0 {
		return name
	}
	return name + "<" + strings.Join(args, ",") + ">"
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
		return typeKey(t.Name, args)
	}
	key := p.resolveName(mod, t.Name)
	if a, ok := p.aliases[key]; ok {
		if len(args) != 0 {
			t.Fail("unexpected type argument for " + key)
		}
		if p.expanding[key] {
			t.Fail("cyclic alias " + key)
		}
		p.expanding[key] = true
		resolved := p.resolveType(p.symbols[key].module, a, nil)
		delete(p.expanding, key)
		return resolved
	}
	return p.instantiateRecord(key, args, t.Pos)
}
func (p *program) instantiateRecord(name string, args []string, at syntax.Pos) string {
	template, ok := p.templates[name]
	if !ok {
		at.Fail("unknown type " + name)
	}
	if len(template.Generics) != len(args) {
		at.Fail("wrong type argument count for " + name)
	}
	key := typeKey(name, args)
	if _, ok := p.records[key]; ok {
		return key
	}
	if len(p.records) > 4096 || len(p.resolving) > 128 || len(key) > 16384 {
		at.Fail("record specialization limit")
	}
	p.resolving[key] = true
	defer delete(p.resolving, key)
	module := p.symbols[name].module
	sub := make(map[string]string)
	r := record{at: template.Pos, kind: template.Kind, visibility: map[string]accessRule{}}
	p.records[key] = r
	for i, param := range template.Generics {
		if param.Type.Name != "" {
			constraint := p.resolveType(module, param.Type, nil)
			if !p.assignable(args[i], constraint) {
				at.Fail(args[i] + " does not implement " + constraint)
			}
		}
		sub[param.Name] = args[i]
	}
	if template.Base.Name != "" {
		r.base = p.resolveType(module, template.Base, sub)
		if p.resolving[r.base] {
			template.Fail("cyclic inheritance")
		}
		parent := p.records[r.base]
		if r.kind != "class" || parent.kind != "class" {
			template.Fail("extends requires a class")
		}
		r.fields = slices.Clone(parent.fields)
		r.visibility = maps.Clone(parent.visibility)
	}
	for _, member := range template.Fields {
		if _, ok := r.visibility[member.Name]; ok {
			member.Fail("duplicate field " + member.Name)
		}
		if member.Access != "public" && r.kind == "interface" {
			member.Fail("interface members must be public")
		}
		r.fields = append(r.fields, field{member.Name, p.resolveType(module, member.Type, sub)})
		r.visibility[member.Name] = accessRule{key, member.Access}
	}
	for _, t := range template.Interfaces {
		r.implements = append(r.implements, p.resolveType(module, t, sub))
	}
	p.records[key] = r
	for _, method := range template.Methods {
		if method.Access != "public" && r.kind == "interface" {
			method.Fail("interface members must be public")
		}
		if _, dup := r.visibility[method.Name]; dup {
			method.Fail("field and method conflict " + method.Name)
		}
		member := method.Name
		if method.Accessor != "" {
			member = method.Accessor + "#" + member
		}
		full := key + "." + member
		if _, ok := p.defs[full]; ok {
			method.Fail("duplicate method " + member)
		}
		d := p.signature(full, module, key, method, sub)
		d.abstract = r.kind == "interface"
		if len(d.generics) > 0 {
			method.Fail("method type parameters require a generic record")
		}
		if member == "constructor" && (r.kind != "class" || d.ret != "void") {
			method.Fail("constructor requires a class and must return void")
		}
		if method.Accessor == "get" && (len(d.params) != 1 || d.ret == "void") {
			method.Fail("getter takes no arguments and returns a value")
		}
		if method.Accessor == "set" && (len(d.params) != 2 || d.ret != "void") {
			method.Fail("setter takes one argument and returns void")
		}
		if base := p.method(r.base, member); base != "" && member != "constructor" {
			parent := p.defs[base]
			if !sameSignature(d, parent) || d.access != parent.access || d.access == "private" {
				method.Fail("invalid override " + method.Name)
			}
		}
		p.defs[full] = d
	}
	p.defaultConstructor(key, module)
	return key
}
func sameSignature(a, b decl) bool {
	if a.ret != b.ret || len(a.params) != len(b.params) {
		return false
	}
	for i := 1; i < len(a.params); i++ {
		if a.params[i].t != b.params[i].t {
			return false
		}
	}
	return true
}
func (p *program) underlying(t string) string {
	if c := p.constraints[t]; c != "" {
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
		if !found || actual.access != "public" || !sameSignature(d, actual) {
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
	return typeKey(name, args)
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
func (p *program) checkBindings(d decl, args []string, at syntax.Pos) map[string]string {
	if len(d.generics) != len(args) {
		at.Fail(fmt.Sprintf("expected %d type arguments, got %d", len(d.generics), len(args)))
	}
	sub := map[string]string{}
	for i, g := range d.generics {
		if args[i] == "" {
			at.Fail("cannot infer type argument " + g.name)
		}
		if constraint := p.constraints[g.t]; constraint != "" && !p.assignable(args[i], constraint) {
			at.Fail(args[i] + " does not implement " + constraint)
		}
		sub[g.t] = args[i]
	}
	return sub
}
