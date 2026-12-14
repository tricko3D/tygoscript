package main

/*
#cgo noescape enter
#cgo nocallback enter
#include "native.h"
*/
import "C"
import (
	"runtime"
	"unsafe"
)

func install(data []byte) unsafe.Pointer {
	ptr := C.install(unsafe.Pointer(&data[0]), C.size_t(len(data)))
	if ptr == nil {
		panic("could not allocate executable memory")
	}
	return ptr
}
func release(ptr unsafe.Pointer, size int) {
	if C.munmap(ptr, C.size_t(size)) != 0 {
		panic("could not release executable memory")
	}
}

var nativeWorkers = make(chan struct{}, runtime.GOMAXPROCS(0))

func step(p unsafe.Pointer, off int, v []uint64, ticks uint32) (int, uint32) {
	nativeWorkers <- struct{}{}
	defer func() { <-nativeWorkers }()
	result := uint64(C.enter(unsafe.Add(p, off), (*C.uint64_t)(&v[0]), C.uint64_t(ticks)))
	return int(uint32(result)), uint32(result >> 32)
}
