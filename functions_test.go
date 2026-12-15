package main

import "testing"

func TestClosureInference(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 function identity<T>(x:T):T{return x;}
 function transform<A,B>(x:A, f:Fn<A,B>):B{return f(x);}
 function apply(f:(x:i32,y:i32)=>i32):i32{return f(20,22);}
 function invoke(f:Fn<void>){f();}
 function main(){
   let a=atomic();
   let storeAnswer=()=>store(a,42);
   invoke(storeAnswer);
   assert(load(a)==42);
   let storeZero:Fn<void>=()=>{store(a,0);};
   storeZero();
   assert(load(a)==0);
   let named:Fn<i64,i64>=identity;
   let inc:(n:i64)=>i64=x=>x+1;
   let twice:Fn<i64,i64>=(value)=>{return inc(inc(value));};
   assert(twice(named(4))==6);
   let inferred=(v:i64)=>{if(v>0){return v;}return -v;};
   assert(inferred(-1)==1);
   assert(apply((x,y)=>x+y)==42);
   assert(apply((x,y:i32)=>x+y)==42);
   assert(transform(4,n=>n*2)==8);
   assert(transform("four",s=>len(s))==4);
   let nested:Fn<i64,Fn<i64,i64>>=x=>y=>x+y;
   assert(nested(3)(4)==7);
   let f:((s:string)=>i64)?=None;
   assert((f?.("x")??-1)==-1);
   f=Some(s=>len(s));
   assert((f?.("abc")??0)==3);
   let arr:Array<i64>?=None;
   assert((arr?.[1/0]??7)==7);
   arr=Some(array<i64>(3,9));
   assert((arr?.[2]??7)==9);
   let hook:Fn<i64,void>?=None;
   hook?.(1/0);
   hook=Some(x=>store(a,x));
   hook?.(123);
   assert(load(a)==123);
   let flag=true;
   assert(match(flag){true if flag=>true,_=>false});
   assert(match(flag){true if (flag)=>true,_=>false});
   let v:(i64|string)?=Some(Right("yes"));
   assert(match(v){Some(Right(s))=>s=="yes",_=>false});
 }`)
	for range 12 {
		p.execute("main")
	}
}
func TestClosureErrors(t *testing.T) {
	for _, tc := range []struct{ source, msg string }{
		{"function f(){let foo=x=>x;}", "cannot infer parameter"},
		{"function f(){let foo:Fn<i64,i64>=(x,y)=>x;}", "parameter count"},
		{"function f(){let foo:Fn<i64,bool>=x=>x;}", "expected bool"},
		{"function f(){let foo:Fn<void>=()=>42;}", "expected void"},
		{"function f(){let foo=()=>{return gc();};}", "void expression"},
		{"function f(){let foo=()=>{if(true){return 3;}};}", "missing return"},
		{"function f(){let x=2;x?.();}", "expected optional"},
		{"function f(){let q:Array<i64>?=None;q?.[0]=42;}", "optional assignment"},
		{"function id<T>(v:T):T{return v;}function f(){let g=id;}", "cannot infer type"},
		{"function id<T>(v:T):T{return v;}function f(){let g:Fn<bool,i64>=id;}", "expected Fn"},
	} {
		rejects(t, func() { compileSource(t, tc.source) }, tc.msg)
	}
}

func TestVoidInference(t *testing.T) {
	isolate(t)
	const declarations = `
	 function noop(){}
	 function result<T>(f:Fn<T>):T?{return None;}
	 function pass<T>(f:Fn<T>):Fn<T>{return f;}
	 function keep<T>(v:T):T{return v;}
	 class Box { wrap<T>(f:Fn<T>):T?{return None;} }
	`
	for _, body := range []string{
		"let a = result(noop);",
		"let a = result(()=>{});",
		"let a = Box().wrap(noop);",
		"let a = pass(noop);",
		"let a:Fn<Fn<void>,Fn<void>>=pass;",
	} {
		t.Run(body, func(t *testing.T) {
			rejects(t, func() { compileSource(t, declarations+"function main(){"+body+"}") }, "void is not a value type")
		})
	}
	p := compileSource(t, declarations+`
	 function get():Fn<void>{return noop;}
	 function main(){
	   let f:Fn<void>=keep(noop);
	   f();
	   let v:Fn<void>?=result(get);
	   assert(match(v){None=>true,Some(_)=>false});
	   let g=pass(get);
	   g()();
	 }
	`)
	for range 10 {
		p.execute("main")
	}
}

func TestClosureScopes(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	struct Pair { n:i64; }
	function main(){
		const x=42;
		let a=()=>{let x=5; x++; return x;};
		let b=()=>match(Some(5)){Some(x) if x>0=>x,_=>x};
		let c=()=>{let s=0;for(let x=0;x<5;x++){s+=x;}return s+x;};
		let d=()=>{let x=x+3; x++;return x;};
		let e=()=>{let {n:x}=Pair(5);return ()=>x+1;};
		let f=()=>{if (true) {let x=0;assert(x==0);}return x;};
		let g=()=>()=>()=>x;
		let h=()=>((x:i64)=>x+5);
		let q=channel<i64>(1);
		let k=()=>select {case let x=recv(q)=>x,default=>x};
		assert(a()==6);
		assert(b()==5);
		assert(c()==52);
		assert(d()==46);
		assert(e()()==6);
		assert(f()==42);
		assert(g()()()==42);
		assert(h()(1)==6);
		assert(k()==42);
		send(q,7);
		assert(k()==7);
	}`)
	for range 12 {
		p.execute("main")
	}
	var captured []int
	for _, o := range p.funcs["main"].ops {
		if o.k == "closure" {
			captured = append(captured, len(o.args))
		}
	}
	want := []int{0, 1, 1, 1, 0, 1, 1, 0, 2}
	if len(captured) != len(want) {
		t.Fatal(captured)
	}
	for i, n := range want {
		if captured[i] != n {
			t.Fatalf("capture counts %v want %v", captured, want)
		}
	}
	for _, s := range []string{
		"let x=1;let f=()=>{let x=2;let x=3;};",
		"let x=1;let f=(x:i64)=>{let x=2;};",
		"let x=1;let f=()=>{let x=x+1;let x=3;};",
	} {
		rejects(t, func() { compileSource(t, "function main(){"+s+"}") }, "duplicate binding")
	}
}
