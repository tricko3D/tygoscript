package main

/*
#cgo noescape enter
#cgo noescape publish_code
#cgo nocallback publish_code
#cgo nocallback enter
#include "native.h"
*/
import "C"
import (
	"math/bits"
	"os"
	"runtime"
	"sync"
	isa "tygo/internal/machine"
	"unsafe"
)

var imageIdentity = sync.OnceValue(func() [16]byte {
	var id [16]byte
	if C.image_uuid((*C.uint8_t)(&id[0])) == 0 {
		return [16]byte{}
	}
	return id
})

type mapping struct {
	base unsafe.Pointer
	size int
}
type codeArena struct {
	mu      sync.Mutex
	regions []mapping
	used    int
}

func (a *codeArena) install(code []byte) unsafe.Pointer {
	if len(code) == 0 || len(code)%isa.Alignment != 0 {
		panic("invalid executable length")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	space := align(len(code), 128)
	if len(a.regions) == 0 || space > a.regions[len(a.regions)-1].size-a.used {
		n := align(space, os.Getpagesize())
		ptr := C.allocate_code(C.size_t(n))
		if ptr == nil {
			panic("could not allocate executable memory")
		}
		a.regions = append(a.regions, mapping{ptr, n})
		a.used = 0
	}
	ptr := unsafe.Add(a.regions[len(a.regions)-1].base, a.used)
	C.publish_code(ptr, unsafe.Pointer(&code[0]), C.size_t(len(code)))
	a.used += space
	return ptr
}
func (a *codeArena) close() {
	failed := false
	for _, r := range a.regions {
		if C.munmap(r.base, C.size_t(r.size)) != 0 {
			failed = true
		}
	}
	a.regions = nil
	a.used = 0
	if failed {
		panic("could not release executable memory")
	}
}

var nativeWorkers = make(chan struct{}, runtime.GOMAXPROCS(0))

func classStep(p unsafe.Pointer, v []uint64, ticks uint32, plan *memoryAccess, receiver any) (int, uint32) {
	var words [maxScalarFields]uint64
	var target *obj
	if receiver != nil {
		target = receiver.(*obj)
		if target.value || len(target.fields) < bits.Len32(plan.fields) {
			panic("class layout mismatch")
		}
		if plan.write {
			target.mu.Lock()
			defer target.mu.Unlock()
		} else {
			target.mu.RLock()
			defer target.mu.RUnlock()
		}
		for mask := plan.fields; mask != 0; mask &= mask - 1 {
			i := bits.TrailingZeros32(mask)
			if target.fields[i].ref != nil {
				panic("managed field in scalar projection")
			}
			words[i] = target.fields[i].bits
		}
	}
	code := C.enter(p, (*C.uint64_t)(&v[0]), C.uint64_t(ticks), (*C.uint8_t)(unsafe.Pointer(&words[0])), maxScalarFields)
	if target != nil {
		for mask := plan.mutable; mask != 0; mask &= mask - 1 {
			i := bits.TrailingZeros32(mask)
			target.fields[i].bits = words[i]
		}
	}
	return int(uint32(code)), uint32(code >> 32)
}

func step(p unsafe.Pointer, off int, v []uint64, ticks uint32, plan *memoryAccess, refs []any) (int, uint32) {
	nativeWorkers <- struct{}{}
	defer func() { <-nativeWorkers }()
	if plan != nil && plan.fields != 0 {
		return classStep(unsafe.Add(p, off), v, ticks, plan, refs[plan.slot])
	}
	var data *C.uint8_t
	var count C.size_t
	if plan != nil && refs[plan.slot] != nil {
		a := refs[plan.slot].(*array)
		if plan.write {
			a.mu.Lock()
			defer a.mu.Unlock()
		} else {
			a.mu.RLock()
			defer a.mu.RUnlock()
		}
		if plan.width != 0 {
			if a.format.stride != plan.width || len(a.data)/plan.width != a.count || len(a.format.columns) != len(plan.columns) {
				panic("array layout mismatch")
			}
			data = (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(a.data)))
		}
		count = C.size_t(a.count)
	}
	result := uint64(C.enter(unsafe.Add(p, off), (*C.uint64_t)(&v[0]), C.uint64_t(ticks), data, count))
	return int(uint32(result)), uint32(result >> 32)
}
