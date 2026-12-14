package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestNewFrontend(t *testing.T) {
	isolate(t)
	sources := ""
	for _, name := range []string{"composition", "coroutines"} {
		sources += string(must(os.ReadFile("examples/" + name + ".tg")))
	}
	m := compileSource(t, sources)
	for n, d := range m.defs {
		if strings.HasPrefix(n, "test") && len(d.params) == 0 {
			t.Run(n, func(t *testing.T) {
				for range 40 {
					m.execute(n)
				}
			})
		}
	}
}
func TestSemanticErrors(t *testing.T) {
	for i, test := range []struct{ source, msg string }{
		{"struct A {b:B} struct B {a:A}", "recursive value"},
		{"class A extends B{} class B extends A{}", "cyclic inheritance"},
		{"type A=B;type B=A;", "cyclic alias"},
		{"interface I {f(v:i64):i64;} class A implements I{f(v:string):i64{return 1}}", "does not implement"},
		{"class A {private f():i64{return 42}} function g(a:A):i64{return a.f()}", "private"},
		{"class A {protected x:i64} function g(a:A):i64{return a.x}", "protected"},
		{"class A {get q():i64 {return 1} set q(v:bool){}}", "property accessor type mismatch"},
		{"class A {private q:i64;constructor(n:i64){if(n==0){this.q=1}}}", "uninitialized field"},
		{"class A {private q:i64;constructor(n:i64){this.q=this.q+n}}", "uninitialized field"},
		{"class A {private q:i64;constructor(n:i64){let a=this;this.q=n}}", "uninitialized field"},
		{"function f(x:Option<i64,i64>){}", "wrong type argument"},
		{"function f<T>(x:T):bool{return x}", "expected bool"},
		{"function f<T>(x:T):T{return unknown}", "unknown binding"},
		{"interface Named{name:string}function show<T extends Named>(x:T):string{return x.name}function main(){show(1)}", "does not implement"},
		{"function f(x:i64,x:i64){}", "duplicate parameter"},
		{"function f(x:i64??):i64{return match(x){Some(Some(v))=>v,None=>0}}", "non-exhaustive"},
		{"function f(x:i64?):i64{return match(x){Some(v) if v>0=>v,None=>0}}", "non-exhaustive"},
		{"function f(x:i64?):i64{return match(x){Some(v)=>v,None=>0,None=>1}}", "unreachable pattern"},
		{"function f(){const x=1;x=2}", "constant"},
		{"function f(){let x=2;break}", "outside loop"},
		{"function f(){let a=channel<i64>(1);select {case send(a,false)=>1,default=>2}}", "expected i64"},
		{"function f(){let x=2;select {default=>x,default=>x}}", "duplicate default"},
		{"function f(){let n:i64=3;n.x=2}", "unknown field"},
		{"function f(){let n=1;new n()}", "invalid function value"},
		{"function f(){let x=1 = = 2}", "expected expression"},
		{"function f(){let null=1}", "expected binding"},
		{"function f(){let coro=1}", "expected binding"},
		{"function f(){let n=Some(print(1))}", "void payload"},
		{"function f(){let ch=channel<i64>(0);let q=channel<string>(0);select(ch,q)}", "expected Channel"},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			rejects(t, func() { compileSource(t, test.source) }, test.msg)
		})
	}
}
func TestModuleScopes(t *testing.T) {
	isolate(t)
	setup := func() *program {
		m := newProgram()
		t.Cleanup(m.close)
		m.dependencies[""] = map[string]bool{"a": true, "b": true}
		for _, mod := range []string{"a", "b"} {
			m.module = mod
			m.parseFile(mod+".tg", fmt.Sprintf(`
     struct State {n:i64}
     function hidden():string{return %q}
     export function show<T>(v:T):string{return hidden()+typeName<T>()}
     export class Public{v:string; get text():string{return this.v}}
     function main(){assert(false)}
   `, mod))
		}
		m.module = ""
		return m
	}
	m := setup()
	m.parse(`import {show as first, Public as A} from "a";
 import {show as second, Public as B} from "b";
 function main(){
  assert(first(5)=="ai64")
  assert(second("ok")=="bstring")
  assert(A("x").text+B("y").text=="xy")
 }`)
	m.check()
	m.execute("main")
	for _, test := range []struct{ src, msg string }{
		{`import {hidden} from "a"`, "missing export"},
		{`function main(){hidden()}`, "unknown function"},
		{`function f(x:State){}`, "unknown type"},
		{`function main(){show(1)}`, "unknown function"},
		{`import {show} from "a"; import {show} from "b"`, "duplicate imported"},
	} {
		rejects(t, func() { m := setup(); m.parse(test.src); m.check() }, test.msg)
	}
	m2 := setup()
	m2.check()
	rejects(t, func() { m2.execute("main") }, "parameterless")
}

func TestGenericBodyImmutable(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 function f<T>(x:T):T{let a:Option<T>=Some(x);return a??x}
 function main(){assert(f(1)==1);assert(f(true));assert(f("x")=="x")}
 `)
	for range 20 {
		m.execute("main")
	}
	for _, key := range []string{"f<i64>", "f<bool>", "f<string>"} {
		if f := m.funcs[key]; f == nil || f.machine.images[1].Load() == nil {
			t.Fatal("missing specialization", key)
		}
	}
}
func TestDiagnosticPosition(t *testing.T) {
	m := newProgram()
	defer m.close()
	m.parseFile("bad.tg", "function f(){\n  let x=missing()\n}")
	rejects(t, m.check, "bad.tg:2:9: unknown function missing")
}
