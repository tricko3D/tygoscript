package main

import (
	"bytes"
	"testing"
	"unsafe"
)

func TestMachine(t *testing.T) {
	isolate(t)
	m := compileSource(t, "function main():i64{return 41+1}")
	f := m.funcs["main"]
	for range 10 {
		img := f.compile(false)
		v := make([]uint64, len(f.types)*2)
		pc, ticks := step(img.base, img.entries[0], v, 2718)
		if ticks != 2718 {
			t.Fatal("corrupt loop counter")
		}
		if f.ops[pc].k != "return" || v[f.ops[pc].a] != 42 {
			t.Fatal(v)
		}
		if !bytes.Equal(unsafe.Slice((*byte)(img.base), len(img.code)), img.code) {
			t.Fatal("mapped bytes differ")
		}
	}
	for i := range 2 {
		if f.machine.images[i].Load() == nil {
			t.Fatalf("missing tier %d", i)
		}
	}
}
func TestServiceLoopPromotion(t *testing.T) {
	isolate(t)
	const src = `
 function square(n:i64):i64{return n*n+2;}
 function main():i64{
   let i=0;
   let total=0;
   while(i<1000000){total+=square(i);i++;}
   return total;
 }`
	for _, cached := range []bool{false, true} {
		m := compileSource(t, src)
		if result := m.execute("main").bits; result != 333332833335500000 {
			t.Fatal(result)
		}
		img := m.funcs["main"].machine.images[1].Load()
		if img == nil || img.cached != cached {
			t.Fatalf("missing promoted caller, warm=%v", cached)
		}
		m.close()
	}
}
