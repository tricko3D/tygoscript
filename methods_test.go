package main

import "testing"

func TestGenericMethods(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 interface Render {show<V>(value:V):string;}
 interface Named {name:string;}
 class Root {
   show<T>(v:T):string{return "base "+typeName<T>();}
   identity<T>(v:T):T{return v;}
   label<T extends Named>(v:T):string{return v.name;}
 }
 class Child extends Root {
   show<U>(v:U):string{return super.show<U>(v)+" child";}
   name:string;
 }
 class Printer<K> implements Render {
   key:K;
   show<T>(v:T):string{return typeName<K>()+"/"+typeName<T>();}
   transform<T>(f:Fn<K,T>):T{return f(this.key);}
   sendTo<T>(q:Channel<T>,v:T){send(q,v);}
 }
 function render<A extends Render,B>(target:A,v:B):string{return target.show(v);}
 function throughInterface(target:Render):string{return target.show<i16>(3);}
 function testIdentity<T>(v:T):T{return v;}
 function main(){
   let a:Root=Child("Ada");
   assert(a.show("x")=="base string child");
   assert((a.identity<i64?>(None)??42)==42);
   let narrow:i8=a.identity(7);
   assert(narrow==7);
   let x:u8=testIdentity(255);
   assert(x==255);
   assert(a.label(Child("Bob"))=="Bob");
   let p=Printer<i64>(3);
   assert(throughInterface(p)=="i64/i16");
   assert(throughInterface(a)=="base i16 child");
   assert(render(p,true)=="i64/bool");
   assert(render(a,1)=="base i64 child");
   assert(p.transform((v:i64)=>v*2)==6);
   let q=channel<string>(0);
   coro p.sendTo(q,"sent");
   assert(recv(q)=="sent");
 }`)
	for range 15 {
		p.execute("main")
	}
	main := p.funcs["main"]
	target := p.funcs["Root.identity<i8>"]
	inlined := false
	for _, site := range main.inline {
		if site.callee == target {
			inlined = true
		}
	}
	if !inlined || target == nil || target.machine.images[0].Load() == nil {
		t.Fatal("missing specialized inline site")
	}
	for _, o := range main.optimize().ops {
		if o.k == "method" && o.name == "identity" && len(o.typeArgs) == 1 && o.typeArgs[0] == "i8" {
			t.Fatal("optimized caller retained identity dispatch")
		}
	}
	for _, name := range []string{"Root.show<i16>", "Child.show<i16>", "Printer<i64>.show<i16>", "Printer<i64>.sendTo<string>"} {
		if p.funcs[name] == nil || p.funcs[name].machine.images[1].Load() == nil {
			t.Error("missing optimized method", name)
		}
	}
}

func TestGenericMethodErrors(t *testing.T) {
	for _, tc := range []struct{ source, msg string }{
		{"class A{f<T>(x:T):bool{return x;}}", "expected bool"},
		{"class A{f<T>(x:T):T{return x;}}class B extends A{f<U>(x:bool):bool{return x;}}", "invalid override"},
		{"class A{f<T>(x:T):T{return x;}}class B extends A{f(x:i64):i64{return x;}}", "invalid override"},
		{"class A{get x<T>():i64{return 1;}}", "cannot be generic"},
		{"class A{constructor<T>(v:T){}}", "cannot be generic"},
		{"class A{f<T>(v:T):T{return v;}}function main(){A().f<i64>(true);}", "expected i64"},
		{"interface I{f<T>(x:T):T;}class B implements I{f(x:i64):i64{return x;}}", "does not implement"},
		{"interface I{name:string;}class A{f<T extends I>(v:T):string{return v.name;}}function main(){A().f(1);}", "does not implement"},
		{"interface I{name:string;}class A{f<T extends I>(v:T):T{return v;}}class B extends A{f<U>(x:U):U{return x;}}", "invalid override"},
		{"function f<T>(x:T){f<SomeType<T>>(SomeType<T>(x));}struct SomeType<T>{v:T;}", "specialization limit"},
	} {
		rejects(t, func() { compileSource(t, tc.source) }, tc.msg)
	}
}

func TestDependentConstraints(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	interface Value<T>{value:T;}
	interface Fetch<T>{getValue():T;}
	interface Apply<T>{apply(x:T);}
	interface Reader{read<T,U extends Value<T>>(v:U):T;}
	struct Cell<T>{value:T;getValue():T{return this.value;}}
	class Store{apply(n:i32){assert(n==42);}}
	type Entry<T,U extends Value<T>>=U?;
	struct Holder<T,U extends Value<T>> {
		data:U;
		read():T{return this.data.value;}
		from<V extends Value<T>>(other:V):T{return other.value;}
	}
	class Base implements Reader {read<T,U extends Value<T>>(v:U):T{return v.value;}}
	class Sub extends Base {read<X,Y extends Value<X>>(v:Y):X{return super.read<X,Y>(v);}}
	function read<A,B extends Value<A>>(v:B):A{return v.value;}
	function fetch<A,B extends Fetch<A>>(v:B):A{return v.getValue();}
	function sendTo<A,B extends Apply<A>>(target:B,x:A){target.apply(x);}
	function nested<A,B extends Value<A>,C extends Value<B>>(x:C):A{return x.value.value;}
	function dispatch(v:Reader, value:Cell<i64>):i64{return v.read(value);}
	function main(){
		let x=Cell<i64>(42);
		let h=Holder<i64,Cell<i64>>(x);
		let entry:Entry<i64,Cell<i64>>=Some(x);
		assert(h.read()==42 && h.from(x)==42);
		assert((entry?.value??0)==42);
		assert(read<i64,Cell<i64>>(x)==42);
		let a=read(x);
		let b=fetch(x);
		let c=nested(Cell<Cell<i64>>(x));
		let d=dispatch(Sub(),x);
		let e:Fn<Cell<i64>,i64>=read;
		assert(a==42 && b==42 && c==42 && d==42 && e(x)==42);
		sendTo(Store(),42);
		let y=Cell<string>("typed");
		assert(read(y)=="typed" && fetch(y)=="typed");
	}`)
	for range 16 {
		p.execute("main")
	}
}

func TestDependentConstraintErrors(t *testing.T) {
	const prefix = `interface Value<T>{value:T;} struct Cell<T>{value:T;} `
	for _, tc := range []struct{ source, msg string }{
		{"function read<T,U extends Value<T>>(v:U):T{return v.value;}function f(){read<i64,Cell<bool>>(Cell<bool>(true));}", "does not implement Value<i64>"},
		{"struct H<T,U extends Value<T>>{n:U;} function f(x:H<bool,Cell<string>>){}", "does not implement Value<bool>"},
		{"type A<T,U extends Value<T>>=U?; function f(x:A<bool,Cell<i64>>){}", "does not implement Value<bool>"},
		{"class Base{f<T,U extends Value<T>>(x:U){}}class Child extends Base{f<X,Y extends Value<bool>>(x:Y){}}", "invalid override"},
		{"interface R{f<T,U extends Value<T>>(x:U);}class C implements R{f<X,Y extends Value<i32>>(x:Y){}}", "does not implement R"},
		{"function read<T,U extends Value<T>>(v:U):T{return v.value;}class Private{private value:bool;}function f(p:Private){read(p);}", "does not implement"},
		{"function bad<A extends Value<B>,B>(x:A):B{return x.value;}", "unknown type B"},
		{"function bad<T,U extends Value<T>>(x:U):string{return x.value;}", "expected string"},
	} {
		rejects(t, func() { compileSource(t, prefix+tc.source) }, tc.msg)
	}
}
