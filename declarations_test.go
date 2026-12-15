package main

import "testing"

func TestForwardRecords(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 type Link<T>=Node<T>?;
 type Edge<T extends Named>=Option<T>;
 interface Named {name:string;}
 class Base {
   child:Child?;
   named:Edge<Child>;
   getChild():Child? {return this.child;}
   label():string {return "base";}
 }
 class Child extends Base {
   name:string;
   callback():Fn<string> {return fn():string {return super.label()+this.name;};}
 }
 class Node<T> {key:T; next:Link<T>;}
 class Foo { value:Bounded<Foo>?; name:string; }
 class Bounded<U extends Named>{item:U;}
 function main(){
   let a=Child(None,None,"A");
   let b=Base(Some(a),Some(a));
   assert((b.getChild()?.name??"")=="A");
   let f=a.callback();
   assert(f()=="baseA");
   let node=Node<i64>(42,None);
   node.next=Some(node);
   assert((node.next?.key??0)==42);
   let parent=Foo(None,"parent");
   let copy=Bounded<Foo>(parent);
   parent.value=Some(copy);
   assert(copy.item.name=="parent");
 }`)
	for range 15 {
		p.execute("main")
	}
}

func TestValueReceivers(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 interface Count {inc():i64;get current():i64;}
 struct Counter {
   private n:i64;
   constructor(x:i64){this.n=x*2;}
   inc():i64{this.n++;return this.n;}
   get current():i64{return this.n;}
   set current(x:i64){this.n=x;}
   update(q:Channel<i64>){this.n++;send(q,this.n);}
 }
 struct State<T>{value:T;}
 class Store {s:State<Counter>;}
 function before(c:Counter,x:i64):i64{return c.current;}
 function run<T extends Count>(c:T):i64{return c.inc();}
 function main(){
   let c=Counter(2);
   let other=c;
   assert(c.inc()==5 && c.current==5 && other.current==4);
   assert(before(c,c.inc())==5 && c.current==6);
   let s=State<Counter>(c);
   let store=Store(s);
   assert(store.s.value.inc()==7);
   assert(store.s.value.current==7 && c.current==6 && s.value.current==6);
   let counts=array<State<Counter>>(2,s);
   counts[1].value.inc();
   counts[0].value.current=99;
   assert(counts[0].value.current==99 && counts[1].value.current==7);
   let d:Count=c;
   d.inc();assert(d.current==7 && c.current==6);
   let values=array<Count>(2,d);
   values[1].inc();
   assert(values[0].current==7 && values[1].current==8);
   assert(run(c)==7 && c.current==6);
   let q=channel<i64>(0);
   coro c.update(q);
   assert(recv(q)==7 && c.current==6);
   let f=fn():i64{return c.inc();};
   assert(f()==7&&f()==7&&c.current==6);
 }`)
	for range 20 {
		p.execute("main")
	}
}
func TestDeclarationErrors(t *testing.T) {
	for _, test := range []struct{ source, msg string }{
		{"class A{x():i64{return 1}}class B extends A{x:bool}", "field and method conflict"},
		{"class A{get x():i64{return 1}}class B extends A{x:bool}", "field and method conflict"},
		{"class A{x():i64{return 1}get x():i64{return 1}}", "property and method conflict"},
		{"class A{get x():i64{return 1}x():i64{return 1}}", "property and method conflict"},
		{"class A{constructor:bool}", "field and method conflict"},
		{"function main(){const x=1;let f=fn(){x=2;};}", "assignment to constant"},
		{"function main(){const x=1;let f=fn(){let g=fn(){x=2;};};}", "assignment to constant"},
		{"type A<T>=B<T>;type B<T>=A<T>;", "cyclic alias"},
		{"type A<T>=Array<T>;function f(x:A){}", "wrong type argument"},
		{"interface Named{name:string;}type A<T extends Named>=Option<T>;class B{x:A<B>;}", "does not implement"},
		{"class A<T> extends B<T>{}class B<T> extends A<T>{}", "cyclic inheritance"},
		{"class A<T>{child:A<Array<T>>;}", "specialization limit"},
		{"struct A{x:i64;constructor(){}}", "uninitialized field"},
		{"struct A{x:i64;constructor(){this.x=6;}} function f(){let a=array<A>(1);}", "initializer"},
		{"struct A{x:i64;private constructor(){this.x=0;}}function main(){A();}", "private member"},
	} {
		rejects(t, func() { compileSource(t, test.source) }, test.msg)
	}
}
