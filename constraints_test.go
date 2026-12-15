package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

func TestNumericConstraints(t *testing.T) {
	isolate(t)
	source := string(must(os.ReadFile("examples/vectors.tg"))) + `
 interface Value<T>{value:T;}
 struct Box<T extends Scalar>{value:T;}
 interface Op {mul<T extends f32|i32>(x:T,y:T):T;}
 class Product implements Op {
    mul<E extends i32|f32>(x:E,y:E):E{return x*y;}
 }
 type Sample<T extends f32|i32>=Vector<T>;
 function apply<T extends Scalar>(v:T):T{return v*v+2;}
 function twice<T extends Scalar,U extends Value<T>>(v:U):T {return v.value+v.value;}
 function width<T extends Scalar>():i64{return sizeOf<T>();}
 function cross<T extends i32|f64,U extends u8|u32>(v:T,n:U):T{
    if(n==0){return v;}return v+v;
 }
 function main(){
    testVectors();
    assert(apply<i8>(100)==18);
    assert(apply<u8>(255)==3);
    assert(apply<f64>(0.5)==2.25);
    assert(apply<number>(0.5)==2.25);
    assert(twice(Box<i32>(21))==42);
    assert(twice(Box<f32>(21))==42);
    assert(width<i8>()==1&&width<number>()==16);
    let sample:Sample<f32>=Vector<f32>(1.5,2);
    assert(squaredLength(sample)==6.25);
    let product:Op=Product();
    assert(product.mul<i32>(6,7)==42);
    assert(product.mul<f32>(0.5,5)==2.5);
    assert(cross<i32,u8>(21,1)==42);
    assert(cross<f64,u32>(21,1)==42);
    let f:Fn<i8,i8>=apply;
    assert(f(2)==6);
 }`
	p := compileSource(t, source)
	for _, typ := range []string{"i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "f32", "f64", "number"} {
		for _, name := range []string{"apply<" + typ + ">", "Vector<" + typ + ">.dot", "squaredLength<" + typ + ">"} {
			f := p.funcs[name]
			if f == nil || !f.verified || f.machine.images[0].Load() != nil || f.machine.images[1].Load() != nil {
				t.Fatalf("expected verified uncompiled specialization %s", name)
			}
		}
	}
	for range 14 {
		p.execute("main")
	}
	for _, typ := range []string{"i8", "u8", "f64", "number"} {
		f := p.funcs["apply<"+typ+">"]
		input, want := val{bits: 3}, val{bits: 11}
		switch typ {
		case "number":
			input, want = val{ref: int64(3)}, val{ref: int64(11)}
		case "f64":
			input, want = val{bits: math.Float64bits(3)}, val{bits: math.Float64bits(11)}
		}
		for range 8 {
			if got := p.run(f.name, []val{input}); got != want {
				t.Fatalf("%s produced %v, want %v", f.name, got, want)
			}
		}
		if f.machine.images[0].Load() == nil || f.machine.images[1].Load() == nil {
			t.Fatalf("missing compiled specialization %s", f.name)
		}
	}
	unused := p.funcs["apply<u64>"].machine
	if unused.images[0].Load() != nil || unused.images[1].Load() != nil {
		t.Fatal("emitted unused specialization")
	}
	for name := range p.funcs {
		if strings.HasPrefix(name, "Vector<$") {
			t.Fatal("emitted an unresolved numeric method", name)
		}
	}
}

func TestNumericConstraintErrors(t *testing.T) {
	for i, tc := range []struct{ source, msg string }{
		{"function bad<T extends i32|f64>(x:T):T{return x&x;}", "integer required"},
		{"function bad<T extends i8|i64>(x:T):T{return 128;}", "literal outside i8"},
		{"function bad<T extends i8|i64>(x:T):T{return x;}function f(){bad(1.0);}", "outside numeric constraint"},
		{"function bad<T extends i8|i64>(x:T):T{return x;}function f(v:i8|i64){bad(v);}", "outside numeric constraint"},
		{"function bad<T extends i8|i64>(x:T):T{return x;}function f<U>(v:U){bad(v);}", "outside numeric constraint"},
		{"function bad<T extends i32|string>(x:T):T{return x;}", "constraint requires"},
		{"function bad<T>():i64{return sizeOf<T>();}", "sizeOf requires a fixed value layout"},
		{"struct Bad<T extends i32|f32>{n:T;integer():T{return this.n^this.n;}}", "integer required"},
		{"struct Box<T extends i32|f32>{n:T;}function f<U extends f32|f64>(b:Box<U>){}", "outside numeric constraint"},
		{"struct Box<T extends i32|f32>{n:T;}function f(b:Box<i64>){}", "outside numeric constraint"},
		{"type Pair<T extends i32|f32>=Array<T>;function f(b:Pair<bool>){}", "outside numeric constraint"},
		{"class A{f<T extends i32|f32>(v:T):T{return v;}}class B extends A{f<U extends i32>(v:U):U{return v;}}", "invalid override"},
		{"function f<A extends i8|u8,B extends i8|u8>(x:A,y:B):A{return x+y;}", "expected"},
		{"type N=i8|i16|i32|i64|u8|u16|u32|u64|f32|f64|number;function f<A extends N,B extends N,C extends N,D extends N>(){}", "numeric specialization limit"},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) { rejects(t, func() { compileSource(t, tc.source) }, tc.msg) })
	}
}
