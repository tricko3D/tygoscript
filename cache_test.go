package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"sync"
	"testing"
)

func TestCacheTierPromotion(t *testing.T) {
	isolate(t)
	const src = `function main():i64{
   let i=0;let x=0
   while(i<1000000){x+=i;i++}
   return x
 }`
	m := compileSource(t, src)
	if m.execute("main").bits != 499999500000 {
		t.Fatal("incorrect OSR sum")
	}
	f := m.funcs["main"]
	for i := range 2 {
		img := f.machine.images[i].Load()
		if img == nil || img.cached {
			t.Fatalf("expected fresh tier %d", i)
		}
	}
	m.close()
	warm := compileSource(t, src)
	if warm.execute("main").bits != 499999500000 {
		t.Fatal("incorrect warm sum")
	}
	mf := warm.funcs["main"].machine
	if mf.images[0].Load() != nil || !mf.images[1].Load().cached {
		t.Fatal("optimized image was not reused")
	}
}
func TestGenericImageSharing(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 class A{a:i64} class B{b:bool} struct C{c:i64}
 function identity<T>(x:T):T{return x}
 function main(){
 assert(identity(A(1)).a==1)
 assert(identity(B(true)).b)
 assert(identity(C(12)).c==12)
 assert(identity(42)==42)
 assert(identity("ok")=="ok")
 }`)
	img := func(t string) *machine { return m.funcs["identity<"+t+">"].machine }
	if img("A") != img("B") || img("A") != img("string") {
		t.Fatal("compatible references did not share code")
	}
	if img("i64") == img("C") || img("i64") == img("A") || img("C") == img("A") {
		t.Fatal("incompatible representations shared code")
	}
	for range 20 {
		m.execute("main")
	}
}
func TestConcurrentCacheCommit(t *testing.T) {
	isolate(t)
	const src = "function main():i64{return 1234}"
	const count = 9
	var ready, finished sync.WaitGroup
	ready.Add(count)
	finished.Add(count)
	for range count {
		m := newProgram()
		m.parse(src)
		m.check()
		go func() {
			defer finished.Done()
			if m.execute("main").bits != 1234 {
				t.Error("wrong value")
			}
			ready.Done()
			ready.Wait()
			m.close()
		}()
	}
	finished.Wait()
	m := compileSource(t, src)
	for _, f := range readBundle(m.images.path) {
		if f.score != hotThreshold {
			t.Fatalf("lost profile increments %d", f.score)
		}
	}
	if m.execute("main").bits != 1234 || m.funcs["main"].machine.images[1].Load() == nil {
		t.Fatal("profile not promoted")
	}
}
func TestCacheBounds(t *testing.T) {
	input := bundle{{1}: storedFunction{score: 3, tiers: [2]artifact{{code: []byte{1, 2, 3, 4}, entries: map[int]int{0: 0}}, {}}}}
	data := encodeBundle(input, "original")
	if !bytes.Equal(encodeBundle(decodeBundle(data, "original"), "original"), data) {
		t.Fatal("not deterministic")
	}
	if decodeBundle(data, "other") != nil {
		t.Fatal("accepted wrong namespace")
	}
	for n := range len(data) {
		truncated := bytes.Clone(data[:n])
		if n >= 32 {
			sum := checksum("original", truncated[32:])
			copy(truncated, sum[:])
		}
		if decodeBundle(truncated, "original") != nil {
			t.Fatalf("size %d", n)
		}
	}
	for _, offset := range []int{40, 76, 80, 84, 88, 92} {
		corrupt := bytes.Clone(data)
		binary.LittleEndian.PutUint32(corrupt[offset:], 0xffffffff)
		sum := checksum("original", corrupt[32:])
		copy(corrupt, sum[:])
		if decodeBundle(corrupt, "original") != nil {
			t.Fatalf("bad field at %d", offset)
		}
	}
}
func TestCacheDependency(t *testing.T) {
	isolate(t)
	run := func(src string) string {
		p := newProgram()
		defer p.close()
		p.module = "math"
		p.parse(src)
		p.module = ""
		p.dependencies[""] = map[string]bool{"math": true}
		p.parse(`import {n} from "math";function main():i64{return n()}`)
		p.check()
		p.execute("main")
		return p.images.path
	}
	a := run("export function n():i64{return 1}")
	b := run("export function n():i64{return 2}")
	if a == b {
		t.Fatal("dependency change left cache valid")
	}
}
func TestReadOnlyCache(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_CACHE", os.DevNull+"/disabled")
	if m := compileSource(t, "function main():i64{return 42}"); m.execute("main").bits != 42 {
		t.Fatal("cache should be optional")
	}
}
func FuzzDecodeBundle(f *testing.F) {
	f.Add([]byte(bundleHeader + "\x00\x00\x00\x00"))
	f.Fuzz(func(t *testing.T, data []byte) {
		sum := checksum("check", data)
		decodeBundle(append(sum[:], data...), "check")
	})
}
