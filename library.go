package main

import (
	"fmt"
	"tygo/internal/syntax"
)

type service func(*task, []string, []val) val
type operation struct {
	signature syntax.Function
	run       service
	validate  func(*program, []string) error
}

var library = map[string]*operation{}
var libraryTypes = map[string]int{}

func provide(module, signature string, run service) *operation {
	f := syntax.Parse(module, "export function "+signature+" {}").Functions[0]
	key := qualify(module, f.Name)
	if library[key] != nil {
		panic("duplicate library operation " + key)
	}
	op := &operation{signature: f, run: run}
	library[key] = op
	return op
}
func (p *program) includeLibrary(module, key string) bool {
	op := library[key]
	if op == nil {
		return false
	}
	if _, exists := p.defs[key]; !exists {
		d := p.signature(key, module, "", op.signature, nil)
		d.intrinsic = true
		p.defs[key] = d
	}
	return true
}
func (b *builder) service(d decl) {
	k := opcode("native")
	if d.intrinsic {
		k = "library"
		op := library[b.family]
		if op.validate != nil {
			if err := op.validate(b.program, b.argumentsOfType); err != nil {
				b.bad(fmt.Sprintf("%s: %v", b.family, err))
			}
		}
	}
	slots := make([]int, b.params)
	for i := range slots {
		slots[i] = i
	}
	result := b.value(b.result, op{k: k, args: slots, name: b.name})
	if b.result == "void" {
		result = -1
	}
	b.emit(op{k: "return", a: result})
}
func okValue(v val) val        { return val{ref: variant{"Ok", v}} }
func errorValue(err error) val { return val{ref: variant{"Err", val{ref: err.Error()}}} }
func checked(v val, err error) val {
	if err != nil {
		return errorValue(err)
	}
	return okValue(v)
}
func stringValue(x string) val { return val{ref: x} }
func intValue(n int) val       { return val{bits: uint64(n)} }
func sequence(t string) bool   { return is(t, "Array") || libraryTypes["List"] == 1 && is(t, "List") }
