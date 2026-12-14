package main

import (
	"fmt"
	"testing"
)

func TestInvalidIR(t *testing.T) {
	p := newProgram()
	cases := []struct {
		types  []string
		params int
		ops    []op
		reason string
	}{
		{[]string{"i64"}, 0, []op{{k: "const", d: 1}, {k: "return", a: 0}}, "bad destination"},
		{[]string{"i64"}, 0, []op{{k: "return", a: 1}}, "bad operand"},
		{[]string{"i64"}, 0, []op{{k: "jmp", d: 3}, {k: "return", a: 0}}, "branch outside"},
		{[]string{"i64"}, 0, []op{{k: "return", a: 0}}, "before initialization"},
		{[]string{"i64", "bool"}, 1, []op{{k: "jz", a: 0, d: 1}, {k: "return", a: 0}}, "bad jz"},
		{[]string{"bool", "i64"}, 1, []op{{k: "jz", a: 0, d: 2}, {k: "const", d: 1}, {k: "return", a: 1}}, "before initialization"},
		{[]string{"Option<i64>", "i64"}, 1, []op{{k: "unwrap", a: 0, d: 1, b: 1}, {k: "return", a: 1}}, "before initialization"},
		{[]string{"bool", "i64"}, 1, []op{{k: "jz", a: 0, d: 0}, {k: "return", a: 1}}, "backedge"},
		{[]string{"i64", "f64"}, 1, []op{{k: "+", a: 0, b: 0, d: 1}, {k: "return", a: 0}}, "bad +"},
		{[]string{"i64"}, 1, []op{{k: "not-real"}, {k: "return", a: 0}}, "unknown opcode"},
		{[]string{"i64"}, 1, []op{{k: "call", name: "missing"}, {k: "return", a: 0}}, "bad call"},
		{[]string{"i64"}, 1, []op{{k: "mov", a: 0, d: 0}}, "branch outside"},
	}
	for i, c := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := fn{name: "invalid", params: c.params, result: "i64", types: c.types, ops: c.ops}
			rejects(t, func() { f.verify(p) }, c.reason)
			if f.machine != nil {
				t.Fatal("generated code for invalid frame")
			}
		})
	}
}
func TestLiveRoots(t *testing.T) {
	m := compileSource(t, `
 class Box {v:i64}
 function f(a:Box,b:Box,flag:bool):i64{
   let x=a.v
   gc()
   if(flag){return x}
   return b.v
 }
 `)
	f := m.funcs["f"]
	for i, o := range f.ops {
		if o.k == "gc" {
			if f.live[i].has(0) || !f.live[i].has(1) {
				t.Fatalf("incorrect live set at GC %v", f.live[i])
			}
			return
		}
	}
	t.Fatal("missing collection")
}
func TestOperandLifetimes(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 class Box{n:i64;}
 function plusOne(s:Box?):Box?{let x=s?;gc();return Some(Box(x.n+1))}
 function main():i64{
  let b=Box(0)
  let i=0
  while(i<4){
   let a=plusOne(Some(b))
   b=a??Box(-5)
   i=i+1
  }
  gc()
  return b.n
 }`)
	for range 12 {
		if r := m.execute("main"); r.bits != 4 {
			t.Fatal(r)
		}
	}
}
