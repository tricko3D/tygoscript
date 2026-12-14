package main

import "testing"

func TestBaseConstruction(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 class Base {
   private id:i64;
   protected constructor(n:i64){ if(n<0){this.id=0;}else{this.id=n;} }
   value():i64{return this.id;}
 }
 class Child extends Base {
   public scale:i64;
   constructor(n:i64){ super(n+1); this.scale=2; }
   value():i64{return super.value()*this.scale;}
 }
 class Grandchild extends Child { text:string; }
 class Config { private state:string; constructor(){this.state="ok";} get value():string{return this.state;} }
 class Special extends Config { id:i64; constructor(n:i64){this.id=n;} }
 class Box<T> { value:T; }
 class Fixed extends Box<i64> { constructor(){super(42);} }
 function main(){
   let a:Base=Child(-5);
   assert(a.value()==0);
   let b=Grandchild(20,"ok");
   assert(b.value()==42 && b.text=="ok");
   assert(Special(3).value=="ok");
   assert(Fixed().value==42);
 }`)
	for range 20 {
		p.execute("main")
	}
}
func TestConstructorRejections(t *testing.T) {
	for _, test := range []struct{ source, msg string }{
		{"class A{x:i64;constructor(){}}", "uninitialized field"},
		{"class A{x:i64;constructor(n:i64){this.x=n;}} class B extends A{constructor(n:i64){this.x=n;}}", "start with super"},
		{"class A{x:i64;} class B extends A{constructor(){super(false)}}", "expected i64"},
		{"class A{private constructor(){}} class B extends A{}", "private base constructor"},
		{"class A{private constructor(){}} class B extends A{constructor(){super()}}", "private"},
		{"class A{constructor(){super()}}", "first statement"},
		{"class A{} class B extends A{constructor(){super();super()}}", "first statement"},
		{"class A{constructor(){this.run();} run(){}}", "escape a constructor"},
		{"class A{constructor(){let f=fn():A{return this;};}}", "escape a constructor"},
		{"class A{constructor(){}} function f(){A(1)}", "expected 0 arguments"},
	} {
		rejects(t, func() { compileSource(t, test.source) }, test.msg)
	}
}
