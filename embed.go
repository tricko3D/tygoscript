package main

/*
#include <stdlib.h>
#include "tygo.h"
*/
import "C"

import (
	"fmt"
	"maps"
	"math"
	"strings"
	"sync"
	"unsafe"
)

type hostModule struct {
	program *program
	calls   int
	roots   int
	shared  sharedScheduler
}
type hostValue struct {
	module *hostModule
	typ    string
	value  val
}

var registry = struct {
	sync.Mutex
	next    C.size_t
	hosts   map[C.size_t]map[string]binding
	modules map[C.size_t]*hostModule
	values  map[C.uint64_t]hostValue
}{values: map[C.uint64_t]hostValue{}, hosts: map[C.size_t]map[string]binding{}, modules: map[C.size_t]*hostModule{}}

func asMessage(err **C.char) {
	if failure := recover(); failure != nil {
		*err = C.CString(strings.ReplaceAll(fmt.Sprint(failure), "\x00", "\\0"))
	}
}
func ctext(ptr *C.char) string {
	if ptr == nil {
		panic("missing C string")
	}
	return C.GoString(ptr)
}

//export TygoNew
func TygoNew() C.size_t {
	registry.Lock()
	defer registry.Unlock()
	registry.next++
	registry.hosts[registry.next] = map[string]binding{}
	return registry.next
}

func register(id C.size_t, name, signature string, target unsafe.Pointer) {
	if name == "" || signature == "" || target == nil {
		panic("invalid native binding")
	}
	registry.Lock()
	defer registry.Unlock()
	host, ok := registry.hosts[id]
	if !ok {
		panic("unknown Tygo host")
	}
	host[name] = binding{target, signature}
}

//export TygoRegister
func TygoRegister(id C.size_t, name *C.char, p unsafe.Pointer) (err *C.char) {
	defer asMessage(&err)
	register(id, ctext(name), "(i64,i64)->i64", p)
	return nil
}

//export TygoBind
func TygoBind(id C.size_t, name, signature *C.char, p unsafe.Pointer) (err *C.char) {
	defer asMessage(&err)
	register(id, ctext(name), ctext(signature), p)
	return nil
}

func hostBindings(id C.size_t) map[string]binding {
	registry.Lock()
	defer registry.Unlock()
	host, ok := registry.hosts[id]
	if !ok {
		panic("unknown Tygo host")
	}
	return maps.Clone(host)
}
func loadProgram(id C.size_t, source *C.char) *program {
	p := newProgram()
	loaded := false
	defer func() {
		if !loaded {
			p.close()
		}
	}()
	p.bindings = hostBindings(id)
	p.parse(ctext(source))
	p.check()
	loaded = true
	return p
}

//export TygoEval
func TygoEval(id C.size_t, source *C.char, out *C.longlong) (err *C.char) {
	defer asMessage(&err)
	if out == nil {
		panic("missing output")
	}
	p := loadProgram(id, source)
	defer p.close()
	if p.defs["main"].ret != "i64" {
		panic("expected main(): i64")
	}
	*out = C.longlong(p.execute("main").bits)
	return nil
}

//export TygoCompile
func TygoCompile(id C.size_t, source *C.char, out *C.size_t) (err *C.char) {
	defer asMessage(&err)
	if out == nil {
		panic("missing output")
	}
	p := loadProgram(id, source)
	registry.Lock()
	defer registry.Unlock()
	registry.next++
	registry.modules[registry.next] = &hostModule{program: p}
	*out = registry.next
	return nil
}
func acquire(id C.size_t) *hostModule {
	registry.Lock()
	defer registry.Unlock()
	mod := registry.modules[id]
	if mod == nil {
		panic("unknown Tygo module")
	}
	mod.calls++
	return mod
}
func (m *hostModule) release() { registry.Lock(); m.calls--; registry.Unlock() }
func dataOf(x C.TygoValue) []byte {
	if int(x.length) < 0 || x.data == nil && x.length != 0 {
		panic("invalid byte slice")
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(x.data)), int(x.length))
}
func (p *program) fromHost(t string, x C.TygoValue) val {
	if t == "number" {
		switch x.kind {
		case C.TYGO_I64:
			return val{ref: int64(x.bits)}
		case C.TYGO_F64:
			return val{ref: float64(x.real)}
		default:
			panic("number requires TYGO_I64 or TYGO_F64")
		}
	}
	a := must(p.abi(t))
	if uint32(x.kind) != a.kind {
		panic("wrong argument kind, expected " + t)
	}
	switch x.kind {
	case C.TYGO_STRING:
		return val{ref: string(dataOf(x))}
	case C.TYGO_RECORD:
		if x.length != C.size_t(a.format.stride) {
			panic("wrong record size")
		}
		return a.format.load(dataOf(x))
	case C.TYGO_BOOL:
		if x.bits > 1 {
			panic("invalid boolean")
		}
	case C.TYGO_F32, C.TYGO_F64:
		f := float64(x.real)
		if t == "f32" && !math.IsInf(f, 0) && math.IsInf(float64(float32(f)), 0) {
			panic("out of range f32")
		}
		return val{bits: floatBits(t, f)}
	default:
		if !integer(t) || convert(t, t, val{bits: uint64(x.bits)}).bits != uint64(x.bits) {
			panic("out of range " + t)
		}
	}
	return val{bits: uint64(x.bits)}
}
func (p *program) toHost(t string, x val) C.TygoValue {
	var result C.TygoValue
	if t == "number" {
		if i, ok := x.ref.(int64); ok {
			result.kind = C.TYGO_I64
			result.bits = C.uint64_t(i)
		} else {
			result.kind = C.TYGO_F64
			result.real = C.double(real(x.ref))
		}
		return result
	}
	a := must(p.abi(t))
	result.kind = C.uint32_t(a.kind)
	switch a.kind {
	case C.TYGO_STRING:
		s := x.ref.(string)
		result.data = C.CString(s)
		result.length = C.size_t(len(s))
	case C.TYGO_RECORD:
		data := make([]byte, a.format.stride)
		a.format.store(data, x)
		result.data = (*C.char)(C.CBytes(data))
		result.length = C.size_t(len(data))
	case C.TYGO_F32, C.TYGO_F64:
		result.real = C.double(real(num(t, x)))
	default:
		result.bits = C.uint64_t(x.bits)
	}
	return result
}

//export TygoCall
func TygoCall(id C.size_t, name *C.char, argv *C.TygoValue, count C.size_t, out *C.TygoValue) (err *C.char) {
	defer asMessage(&err)
	if out == nil {
		panic("missing output")
	}
	mod := acquire(id)
	defer mod.release()
	p := mod.program
	key := ctext(name)
	d, ok := p.defs[key]
	if !ok || d.module != "" || d.owner != "" || d.access != "export" || p.funcs[key] == nil {
		panic("unknown exported function " + key)
	}
	types := make([]string, len(d.params))
	for i, param := range d.params {
		types[i] = param.t
	}
	mod.invoke(key, types, d.ret, nil, argv, count, out, false)
	return nil
}

func (m *hostModule) retain(t string, x val) C.TygoValue {
	registry.Lock()
	defer registry.Unlock()
	registry.next++
	token := C.uint64_t(registry.next)
	registry.values[token] = hostValue{m, t, x}
	m.roots++
	return C.TygoValue{kind: C.TYGO_HANDLE, bits: token}
}
func (m *hostModule) resolve(x *C.TygoValue) hostValue {
	if x == nil || x.kind != C.TYGO_HANDLE {
		panic("expected Tygo handle")
	}
	registry.Lock()
	defer registry.Unlock()
	result, ok := registry.values[x.bits]
	if !ok {
		panic("unknown Tygo handle")
	}
	if result.module != m {
		panic("handle belongs to another module")
	}
	return result
}
func (p *program) requiresHandle(t string) bool {
	if _, ok := abiKinds[t]; ok || t == "number" {
		return false
	}
	if p.records[t].kind != "struct" {
		return true
	}
	l, fixed := p.packedLayout(t, map[string]bool{})
	return !fixed || !l.exposed || !l.fitsABI()
}
func (m *hostModule) invoke(name string, types []string, result string, env []val, argv *C.TygoValue, count C.size_t, out *C.TygoValue, shared bool) {
	if C.size_t(len(types)) != count || argv == nil && count > 0 {
		panic("invalid argument vector")
	}
	inputs := unsafe.Slice(argv, len(types))
	for i := range inputs {
		if &inputs[i] == out {
			panic("arguments require a distinct output")
		}
	}
	p := m.program
	args := make([]val, len(env)+len(types))
	for i, x := range env {
		args[i] = x.clone()
	}
	for i, x := range inputs {
		t := types[i]
		var v val
		if x.kind == C.TYGO_HANDLE {
			root := m.resolve(&x)
			if !p.assignable(root.typ, t) {
				panic("wrong handle type, expected " + t + ", got " + root.typ)
			}
			shared = true
			v = root.value.clone()
		} else {
			if p.requiresHandle(t) {
				panic("expected Tygo handle for " + t)
			}
			v = p.fromHost(t, x)
		}
		args[len(env)+i] = v
	}
	var domain *sharedScheduler
	if shared {
		domain = &m.shared
	}
	retain := p.requiresHandle(result)
	value := p.invoke(name, args, domain)
	if retain {
		*out = m.retain(result, value)
	} else {
		*out = p.toHost(result, value)
	}
}

//export TygoRetain
func TygoRetain(id C.size_t, value, out *C.TygoValue) (err *C.char) {
	defer asMessage(&err)
	if out == nil || out == value {
		panic("missing distinct output")
	}
	m := acquire(id)
	defer m.release()
	root := m.resolve(value)
	*out = m.retain(root.typ, root.value)
	return nil
}

//export TygoHandleType
func TygoHandleType(id C.size_t, value, out *C.TygoValue) (err *C.char) {
	defer asMessage(&err)
	if out == nil || out == value {
		panic("missing distinct output")
	}
	m := acquire(id)
	defer m.release()
	root := m.resolve(value)
	*out = m.program.toHost("string", stringValue(root.typ))
	return nil
}

//export TygoInvoke
func TygoInvoke(id C.size_t, function, argv *C.TygoValue, count C.size_t, out *C.TygoValue) (err *C.char) {
	defer asMessage(&err)
	if out == nil || out == function {
		panic("missing distinct output")
	}
	m := acquire(id)
	defer m.release()
	root := m.resolve(function)
	if !is(root.typ, "Fn") {
		panic("Tygo handle is not callable")
	}
	fn := root.value.ref.(closure)
	types := typeArgs(root.typ)
	m.invoke(fn.name, types[:len(types)-1], types[len(types)-1], fn.env, argv, count, out, true)
	return nil
}

//export TygoDispose
func TygoDispose(value *C.TygoValue) {
	if value != nil {
		if value.kind == C.TYGO_HANDLE {
			registry.Lock()
			if root, ok := registry.values[value.bits]; ok {
				delete(registry.values, value.bits)
				root.module.roots--
			}
			registry.Unlock()
		}
		if value.kind == C.TYGO_STRING || value.kind == C.TYGO_RECORD {
			C.free(unsafe.Pointer(value.data))
		}
		*value = C.TygoValue{}
	}
}

//export TygoFree
func TygoFree(message *C.char) { C.free(unsafe.Pointer(message)) }

//export TygoUnload
func TygoUnload(id C.size_t) (err *C.char) {
	defer asMessage(&err)
	registry.Lock()
	mod := registry.modules[id]
	if mod == nil {
		registry.Unlock()
		panic("unknown Tygo module")
	}
	if mod.calls != 0 {
		registry.Unlock()
		panic("Tygo module is busy")
	}
	if mod.roots != 0 {
		registry.Unlock()
		panic("Tygo module has live handles")
	}
	delete(registry.modules, id)
	registry.Unlock()
	mod.program.close()
	return nil
}

//export TygoDelete
func TygoDelete(id C.size_t) {
	registry.Lock()
	delete(registry.hosts, id)
	registry.Unlock()
}
