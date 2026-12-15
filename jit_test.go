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
		pc, ticks := step(img.base, img.entries[0], v, 2718, nil, nil)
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

func TestPromotionBudget(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_CACHE", "off")
	t.Setenv("TYGO_HOT_LOOP", "")
	const source = `
	function inc(v:i64):i64 { return v+1; }
	function scalar(n:i64):i64 {let s=inc(0); for(let i=0;i<n;i++){s+=1;}return s;}
	function mixed(n:i64):i64 {let s=0; for(let i=0;i<n;i++){s=inc(s);}return s;}
	function packed(n:i64):i64 {let a=array<i64>(n);for(let i=0;i<n;i++){a[i]=i+1;}return a[n-1];}
	function adaptive(n:i64):number {let s:number=0;for(let i=0;i<n;i++){s+=1;}return s;}
	`
	for _, limit := range []string{"0", "-1", "bad", "65536"} {
		t.Setenv("TYGO_HOT_LOOP", limit)
		rejects(t, func() { compileSource(t, source) }, "TYGO_HOT_LOOP")
	}
	for override, expected := range map[string]uint32{"": serviceLoopThreshold, "1": 1, "19": 19, "65535": pollInterval} {
		t.Setenv("TYGO_HOT_LOOP", override)
		m := compileSource(t, source)
		for _, name := range []string{"scalar", "mixed", "packed", "adaptive"} {
			f := m.funcs[name]
			limit := expected
			if name == "scalar" && override == "" {
				limit = pollInterval
			}
			if f.loopBudget != limit {
				t.Fatalf("%s (override %q) got budget %d want %d", name, override, f.loopBudget, limit)
			}
			for n := max(1, int(limit)-1); n <= int(limit); n++ {
				r := m.run(name, []val{{bits: uint64(n)}})
				want := uint64(n)
				if name == "scalar" {
					want++
				}
				if name == "adaptive" {
					r.bits = uint64(r.ref.(int64))
				}
				if r.bits != want || (f.machine.images[1].Load() != nil) != (n == int(limit)) {
					t.Fatalf("%s (override %q) at %d got %d want %d, promoted %v", name, override, n, r.bits, want, f.machine.images[1].Load() != nil)
				}
			}
		}
	}
}
