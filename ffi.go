package main

/*
#cgo LDFLAGS: -lffi
#include "ffi_bridge.h"
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"unsafe"
)

const maxABIWords = 8192
const maxABINodes = 65536
const maxABIDepth = 128

type binding struct {
	target    unsafe.Pointer
	signature string
}
type abiType struct {
	kind   uint32
	typ    string
	format layout
	words  int
}
type foreign struct {
	state           *C.TygoForeign
	init            sync.Once
	problem         string
	library, symbol string
	args            []abiType
	result          abiType
	words           int
}

var abiKinds = map[string]uint32{
	"void": C.TYGO_VOID, "bool": C.TYGO_BOOL,
	"i8": C.TYGO_I8, "i16": C.TYGO_I16, "i32": C.TYGO_I32, "i64": C.TYGO_I64,
	"u8": C.TYGO_U8, "u16": C.TYGO_U16, "u32": C.TYGO_U32, "u64": C.TYGO_U64,
	"f32": C.TYGO_F32, "f64": C.TYGO_F64, "string": C.TYGO_STRING,
}

func (l layout) fitsABI() bool {
	return l.native && l.stride <= maxABIWords*8 && l.nodes <= maxABINodes && l.depth <= maxABIDepth
}

func (p *program) abi(t string) (abiType, error) {
	if kind, ok := abiKinds[t]; ok {
		return abiType{kind: kind, typ: t, words: 1}, nil
	}
	if p.records[t].kind != "struct" {
		return abiType{}, fmt.Errorf("unsupported C ABI type %s", t)
	}
	l, fixed := p.packedLayout(t, map[string]bool{})
	if !fixed || !l.fitsABI() {
		return abiType{}, fmt.Errorf("unsupported C ABI record %s", t)
	}
	return abiType{C.TYGO_RECORD, t, l, (l.stride + 7) / 8}, nil
}
func descriptor(dst []uint32, l layout) []uint32 {
	if len(l.columns) == 0 {
		return append(dst, abiKinds[l.typ])
	}
	dst = append(dst, C.TYGO_RECORD, uint32(len(l.columns)), uint32(l.stride), uint32(l.alignment))
	for _, c := range l.columns {
		dst = append(dst, uint32(c.offset))
	}
	for _, c := range l.columns {
		dst = descriptor(dst, c.value)
	}
	return dst
}
func (a abiType) describe(dst []uint32) []uint32 {
	if a.kind == C.TYGO_RECORD {
		return descriptor(dst, a.format)
	}
	return append(dst, a.kind)
}
func (p *program) bindNative(name string, d decl) {
	resolve := func(t string) abiType {
		a, err := p.abi(t)
		if err != nil {
			d.at.Fail(err.Error())
		}
		return a
	}
	f := &foreign{library: d.library, symbol: d.symbol, result: resolve(d.ret)}
	desc := f.result.describe(nil)
	nodes := f.result.format.nodes
	var params []string
	if len(d.params) > 4096 {
		d.at.Fail("too many native parameters")
	}
	for _, param := range d.params {
		t := resolve(param.t)
		nodes += t.format.nodes
		if t.words+f.words+f.result.words > maxABIWords || nodes > maxABINodes {
			d.at.Fail("native call exceeds by-value ABI limit")
		}
		desc = t.describe(desc)
		f.args = append(f.args, t)
		f.words += t.words
		params = append(params, param.t)
	}
	wanted := "(" + strings.Join(params, ",") + ")->" + d.ret
	if b, ok := p.bindings[name]; ok && d.library == "" {
		if b.signature != wanted {
			d.at.Fail("native " + name + " expects " + wanted + ", registered " + b.signature)
		}
	}
	if strings.ContainsRune(f.library, 0) || strings.ContainsRune(f.symbol, 0) {
		d.at.Fail("NUL in native path or symbol")
	}
	f.state = C.tygo_prepare((*C.uint32_t)(&desc[0]), C.size_t(len(desc)), C.uint(len(f.args)))
	if f.state == nil {
		d.at.Fail("C ABI layout or signature mismatch for " + name)
	}
	if d.library == "" {
		f.state.target = p.bindings[name].target
		f.symbol = name
	}
	p.native[name] = f
}
func (f *foreign) close() {
	if f.state != nil {
		C.tygo_destroy_foreign(f.state)
		f.state = nil
	}
}
func (f *foreign) load() {
	if f.library != "" {
		path, symbol := C.CString(f.library), C.CString(f.symbol)
		defer C.free(unsafe.Pointer(path))
		defer C.free(unsafe.Pointer(symbol))
		if message := C.tygo_open(f.state, path, symbol); message != nil {
			f.problem = C.GoString(message)
			C.free(unsafe.Pointer(message))
			return
		}
	}
	if f.state.target == nil {
		f.problem = "unbound native function " + f.symbol
	}
}
func bytesOf(words []uint64) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(&words[0])), len(words)*8)
}
func (f *foreign) call(args []val) val {
	f.init.Do(f.load)
	if f.problem != "" {
		panic(f.problem)
	}
	inputs := make([]uint64, max(1, f.words))
	out := make([]uint64, max(4, f.result.words))
	offset := 0
	for i, t := range f.args {
		x := args[i]
		switch t.kind {
		case C.TYGO_STRING:
			s := x.ref.(string)
			if strings.ContainsRune(s, 0) {
				panic("embedded NUL in native string argument")
			}
			c := C.CString(s)
			defer C.free(unsafe.Pointer(c))
			inputs[offset] = uint64(uintptr(unsafe.Pointer(c)))
		case C.TYGO_RECORD:
			t.format.store(bytesOf(inputs[offset:]), x)
		default:
			inputs[offset] = x.bits
		}
		offset += t.words
	}
	text := C.tygo_invoke(f.state, (*C.uint64_t)(&inputs[0]), (*C.uint64_t)(&out[0]))
	switch f.result.kind {
	case C.TYGO_VOID:
		return val{}
	case C.TYGO_STRING:
		if text == nil {
			panic("native string result is null")
		}
		return val{ref: C.GoString(text)}
	case C.TYGO_RECORD:
		return f.result.format.load(bytesOf(out))
	case C.TYGO_F32:
		return val{bits: out[0] & math.MaxUint32}
	case C.TYGO_F64:
		return val{bits: out[0]}
	case C.TYGO_BOOL:
		bits := out[0] & 255
		if bits > 1 {
			panic(fmt.Sprintf("native returned invalid bool %d", bits))
		}
		return val{bits: bits}
	default:
		return convert(f.result.typ, f.result.typ, val{bits: out[0]})
	}
}
