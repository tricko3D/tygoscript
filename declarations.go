package main

import (
	"maps"
	"slices"
	"tygo/internal/syntax"
)

type recordRequest struct {
	name         string
	args         []string
	at           syntax.Pos
	depth        int
	active, done bool
}
type requirement struct {
	at                 syntax.Pos
	actual, constraint string
}
type recordBatch struct {
	pending map[string]*recordRequest
	keys    []string
	checks  []requirement
	depth   int
}

func (p *program) beginDeclarations() bool {
	if p.declarations != nil {
		return false
	}
	p.declarations = &recordBatch{pending: map[string]*recordRequest{}}
	return true
}
func (p *program) finishDeclarations() {
	batch := p.declarations
	for i := 0; i < len(batch.keys); i++ {
		p.completeRecord(batch.keys[i])
	}
	for _, c := range batch.checks {
		p.requireConstraint(c.actual, c.constraint, c.at)
	}
	p.declarations = nil
}
func (p *program) argumentsFor(module string, params []syntax.Param, args []string, at syntax.Pos) map[string]string {
	sub := map[string]string{}
	for i, param := range params {
		if param.Type.Name != "" {
			constraint := p.resolveType(module, param.Type, sub)
			p.declarations.checks = append(p.declarations.checks, requirement{at, args[i], constraint})
		}
		sub[param.Name] = args[i]
	}
	return sub
}
func (p *program) instantiateAlias(name string, args []string, at syntax.Pos) string {
	template := p.aliases[name]
	if len(template.Generics) != len(args) {
		at.Fail("wrong type argument count for " + name)
	}
	key := checkedTypeKey(name, args, at)
	if resolved := p.aliasValues[key]; resolved != "" {
		return resolved
	}
	if p.expanding[name] {
		at.Fail("cyclic alias " + name)
	}
	if len(p.aliasValues) > 8192 || len(p.expanding) > 128 {
		at.Fail("alias specialization limit")
	}
	root := p.beginDeclarations()
	p.expanding[name] = true
	module := p.symbols[name].module
	sub := p.argumentsFor(module, template.Generics, args, at)
	resolved := p.resolveType(module, template.Type, sub)
	p.aliasValues[key] = resolved
	delete(p.expanding, name)
	if root {
		p.finishDeclarations()
	}
	return resolved
}

func (p *program) instantiateRecord(name string, args []string, at syntax.Pos) string {
	template, ok := p.templates[name]
	if !ok {
		at.Fail("unknown type " + name)
	}
	if len(template.Generics) != len(args) {
		at.Fail("wrong type argument count for " + name)
	}
	key := checkedTypeKey(name, args, at)
	if _, ok := p.records[key]; ok {
		return key
	}
	root := p.beginDeclarations()
	batch := p.declarations
	if len(p.records) >= 4096 || batch.depth >= 128 {
		at.Fail("record specialization limit")
	}
	p.records[key] = record{at: template.Pos, kind: template.Kind, visibility: map[string]accessRule{}}
	batch.keys = append(batch.keys, key)
	batch.pending[key] = &recordRequest{name: name, args: args, at: at, depth: batch.depth + 1}
	if root {
		p.finishDeclarations()
	}
	return key
}
func (p *program) completeRecord(key string) {
	batch := p.declarations
	item := batch.pending[key]
	if item == nil || item.done {
		return
	}
	if item.active {
		item.at.Fail("cyclic inheritance")
	}
	item.active = true
	oldDepth := batch.depth
	batch.depth = item.depth
	defer func() { batch.depth = oldDepth }()
	template := p.templates[item.name]
	module := p.symbols[item.name].module
	sub := p.argumentsFor(module, template.Generics, item.args, item.at)
	r := p.records[key]
	if template.Base.Name != "" {
		r.base = p.resolveType(module, template.Base, sub)
		if r.kind != "class" || p.records[r.base].kind != "class" {
			template.Fail("extends requires a class")
		}
		p.completeRecord(r.base)
		parent := p.records[r.base]
		r.fields = slices.Clone(parent.fields)
		r.visibility = maps.Clone(parent.visibility)
	}
	for _, member := range template.Fields {
		if member.Name == "constructor" || p.method(r.base, member.Name) != "" || p.method(r.base, "get#"+member.Name) != "" || p.method(r.base, "set#"+member.Name) != "" {
			member.Fail("field and method conflict " + member.Name)
		}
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
			if method.Name == "constructor" || p.method(key, method.Name) != "" {
				method.Fail("property and method conflict " + method.Name)
			}
		} else if p.method(key, "get#"+member) != "" || p.method(key, "set#"+member) != "" {
			method.Fail("property and method conflict " + method.Name)
		}
		full := key + "." + member
		if _, ok := p.defs[full]; ok {
			method.Fail("duplicate method " + member)
		}
		d := p.signature(full, module, key, method, sub)
		d.abstract = r.kind == "interface"
		if len(d.generics) > 0 && (member == "constructor" || method.Accessor != "") {
			method.Fail("constructors and property accessors cannot be generic")
		}
		if member == "constructor" && (r.kind == "interface" || d.ret != "void") {
			method.Fail("constructor requires a class or struct and must return void")
		}
		if method.Accessor == "get" && (len(d.params) != 1 || d.ret == "void") {
			method.Fail("getter takes no arguments and returns a value")
		}
		if method.Accessor == "set" && (len(d.params) != 2 || d.ret != "void") {
			method.Fail("setter takes one argument and returns void")
		}
		if base := p.method(r.base, member); base != "" && member != "constructor" {
			parent := p.defs[base]
			if !p.sameSignature(d, parent) || d.access != parent.access || d.access == "private" {
				method.Fail("invalid override " + method.Name)
			}
		}
		p.defs[full] = d
	}
	p.defaultConstructor(key, module)
	item.done = true
}
