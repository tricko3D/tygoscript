package main

import (
	"crypto/sha256"
	"fmt"
	"hash"
	"maps"
	"os"
	"slices"
	"sync"
	"tygo/internal/syntax"
)

type field struct{ name, t string }
type accessRule struct{ owner, access string }
type record struct {
	at         syntax.Pos
	kind, base string
	fields     []field
	visibility map[string]accessRule
	implements []string
}
type decl struct {
	at                    syntax.Pos
	module, owner, access string
	params                []field
	captures              map[string]bool
	ret                   string
	generics              []field
	inherited             map[string]string
	body                  syntax.Block
	native                bool
	intrinsic             bool
	synthetic             bool
	abstract              bool
	library, symbol       string
}
type sourceUnit struct {
	module string
	unit   syntax.Unit
}
type importedName struct{ module, file, name string }
type symbol struct {
	module, access string
	at             syntax.Pos
}
type program struct {
	layouts      sync.Map
	bindings     map[string]binding
	sourceHash   hash.Hash
	images       *codeCache
	module       string
	units        []sourceUnit
	symbols      map[string]symbol
	imports      map[importedName]string
	dependencies map[string]map[string]bool
	aliases      map[string]syntax.Alias
	aliasValues  map[string]string
	expanding    map[string]bool
	templates    map[string]syntax.Record
	declarations *recordBatch
	constraints  map[string]string
	defs         map[string]decl
	records      map[string]record
	funcs        map[string]*fn
	building     int
	native       map[string]*foreign
}

func newProgram() *program {
	return &program{sourceHash: sha256.New(),
		symbols: map[string]symbol{}, imports: map[importedName]string{}, dependencies: map[string]map[string]bool{},
		aliases: map[string]syntax.Alias{}, aliasValues: map[string]string{}, expanding: map[string]bool{},
		templates: map[string]syntax.Record{}, constraints: map[string]string{},
		defs: map[string]decl{}, records: map[string]record{}, funcs: map[string]*fn{}, native: map[string]*foreign{},
	}
}
func (p *program) parse(src string) { p.parseFile("<source>", src) }
func (p *program) parseFile(file, src string) {
	fmt.Fprintf(p.sourceHash, "%d:%s:%d:", len(p.module), p.module, len(src))
	p.sourceHash.Write([]byte(src))
	p.units = append(p.units, sourceUnit{p.module, syntax.Parse(file, src)})
}
func qualify(module, n string) string {
	if module == "" {
		return n
	}
	return module + "::" + n
}
func (p *program) declare(module, name, access string, at syntax.Pos) string {
	key := qualify(module, name)
	if old, ok := p.symbols[key]; ok {
		at.Fail("duplicate " + name + " first declared at " + old.at.String())
	}
	if primitive(name) || builtinArity(name) != 0 || name == "void" {
		at.Fail("reserved type " + name)
	}
	p.symbols[key] = symbol{module, access, at}
	return key
}
func (p *program) resolveName(module, name string, at syntax.Pos) string {
	if target, ok := p.imports[importedName{module, at.File, name}]; ok {
		return target
	}
	return qualify(module, name)
}
func (p *program) declareUnits() {
	for _, source := range p.units {
		u, mod := source.unit, source.module
		for _, a := range u.Aliases {
			p.aliases[p.declare(mod, a.Name, a.Access, a.Pos)] = a
		}
		for _, r := range u.Records {
			p.templates[p.declare(mod, r.Name, r.Access, r.Pos)] = r
		}
		for _, f := range u.Functions {
			p.declare(mod, f.Name, f.Access, f.Pos)
		}
	}
	for _, source := range p.units {
		for _, item := range source.unit.Imports {
			local := importedName{source.module, item.File, item.Alias}
			if primitive(item.Alias) || builtinArity(item.Alias) != 0 || item.Alias == "void" {
				item.Fail("reserved type " + item.Alias)
			}
			if _, exists := p.symbols[qualify(source.module, item.Alias)]; exists || p.imports[local] != "" {
				item.Fail("duplicate imported name " + item.Alias)
			}
			target := qualify(item.Module, item.Name)
			if p.includeLibrary(item.Module, target) {
				p.imports[local] = target
				continue
			}
			def := p.symbols[target]
			if item.Module == "" || def.access != "export" || !p.dependencies[source.module][item.Module] {
				item.Fail("missing export " + item.Name + " from " + item.Module)
			}
			p.imports[local] = target
		}
	}
	for _, key := range slices.Sorted(maps.Keys(p.aliases)) {
		a := p.aliases[key]
		args := p.genericPlaceholders(key, p.symbols[key].module, a.Generics, nil)
		p.validationCases(args, a.Pos, func(types []string) { p.instantiateAlias(key, types, a.Pos) })
	}
	for _, key := range slices.Sorted(maps.Keys(p.templates)) {
		r := p.templates[key]
		args := p.genericPlaceholders(key, p.symbols[key].module, r.Generics, nil)
		p.validationCases(args, r.Pos, func(types []string) { p.instantiateRecord(key, types, r.Pos) })
	}
	for _, source := range p.units {
		for _, f := range source.unit.Functions {
			key := qualify(source.module, f.Name)
			p.defs[key] = p.signature(key, source.module, "", f, nil)
		}
	}
}

func (p *program) signature(key, module, owner string, f syntax.Function, bindings map[string]string) decl {
	scope := maps.Clone(bindings)
	if scope == nil {
		scope = make(map[string]string)
	}
	d := decl{at: f.Pos, module: module, owner: owner, access: f.Access, inherited: bindings, body: f.Body, native: f.Native, library: f.Library, symbol: f.Symbol}
	if owner != "" {
		d.params = append(d.params, field{"this", owner})
	}
	for i, typ := range p.genericPlaceholders(key, module, f.Generics, bindings) {
		name := f.Generics[i].Name
		d.generics = append(d.generics, field{name, typ})
		scope[name] = typ
	}
	seen := map[string]bool{}
	for _, x := range f.Params {
		if seen[x.Name] {
			x.Fail("duplicate parameter " + x.Name)
		}
		seen[x.Name] = true
		d.params = append(d.params, field{x.Name, p.resolveType(module, x.Type, scope)})
	}
	if f.Result.Name == "void" && len(f.Result.Args) == 0 {
		d.ret = "void"
	} else if f.Result.Name != "" {
		d.ret = p.resolveType(module, f.Result, scope)
	}
	if f.Native && len(d.generics) > 0 {
		f.Fail("native function cannot be generic")
	}
	return d
}
func (p *program) genericPlaceholders(key, mod string, list []syntax.Param, parent map[string]string) []string {
	var params []string
	scope := make(map[string]string, len(parent)+len(list))
	maps.Copy(scope, parent)
	for i, g := range list {
		if scope[g.Name] != "" || primitive(g.Name) || builtinArity(g.Name) != 0 || g.Name == "void" {
			g.Fail("invalid type parameter " + g.Name)
		}
		id := fmt.Sprintf("$%x.%d", key, i)
		constraint := ""
		if g.Type.Name != "" {
			constraint = p.resolveType(mod, g.Type, scope)
			if p.records[constraint].kind != "interface" && len(numericTypes(constraint)) == 0 {
				g.Fail("constraint requires interface or numeric types")
			}
		}
		p.constraints[id] = constraint
		scope[g.Name] = id
		params = append(params, id)
	}
	return params
}
func (p *program) check() {
	p.declareUnits()
	p.validateRecords()
	done := map[string]bool{}
	for round := 0; ; round++ {
		if round > 128 {
			panic("method specialization limit")
		}
		started := len(p.funcs)
		for _, n := range slices.Sorted(maps.Keys(p.defs)) {
			if done[n] {
				continue
			}
			done[n] = true
			d := p.defs[n]
			if d.abstract || p.numericTemplate(d.owner) {
				continue
			}
			if d.native {
				p.bindNative(n, d)
			}
			args := make([]string, len(d.generics))
			for i, g := range d.generics {
				args[i] = g.t
			}
			p.validationCases(args, d.at, func(types []string) { p.build(n, types) })
		}
		p.linkMethods()
		if len(done) == len(p.defs) && len(p.funcs) == started {
			break
		}
	}
	p.validateRecords()
	keys := slices.Sorted(maps.Keys(p.funcs))
	for _, key := range keys {
		p.funcs[key].verify(p)
	}
	rows := os.Getenv("TYGO_PACKED_ROWS")
	if rows != "" && rows != "on" && rows != "off" {
		panic("TYGO_PACKED_ROWS must be on or off")
	}
	for _, key := range keys {
		f := p.funcs[key]
		if p.narrowReferences(f) {
			f.verify(p)
		}
		if p.scalarize(f, rows != "off") {
			f.verify(p)
		}
	}
	p.link()
}
func (p *program) close() {
	for _, fn := range p.native {
		fn.close()
	}
	if p.images != nil {
		p.images.close()
		p.images = nil
	}
}

func (p *program) linkMethods() {
	var candidates []string
	for _, key := range slices.Sorted(maps.Keys(p.funcs)) {
		f := p.funcs[key]
		for _, o := range f.ops {
			if len(o.typeArgs) == 0 {
				continue
			}
			if candidates == nil {
				candidates = slices.Sorted(maps.Keys(p.records))
			}
			receiver := p.underlying(f.types[o.a])
			for _, t := range candidates {
				if p.records[t].kind == "interface" || p.numericTemplate(t) || !p.assignable(t, receiver) {
					continue
				}
				target := p.method(t, o.name)
				if target == "" {
					continue
				}
				p.build(target, o.typeArgs)
			}
		}
	}
}
