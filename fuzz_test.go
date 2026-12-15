package main

import (
	"strings"
	"testing"
	"tygo/internal/syntax"
)

func FuzzCheck(f *testing.F) {
	for _, src := range []string{
		"function main(){}",
		"function main(){let q=channel<string>(0);coro send(q,1);}",
		"class A {x:i64} class B extends A{constructor(n:i64){super(n);}}",
		"struct R<T>{x:T} function f<T>(x:T):R<T>{return R<T>(x);}",
		"function f(x:bool?):i64{return match(x){Some(true)=>1,Some(false)=>2,None=>0}}",
		"function main(){for(let i=0;i<5;i++){if(i==2){continue;}print(i);}}",
		"function f(){let x:Fn<i64,i64>=(n:i64)=>n+1;print(x(0));}",
		"function main(){let x=1;let y=x+1;assert(x<y);}",
		"function f(x:Result<i64,string>):Result<i64,string>{return Ok(x?+1)}",
		"class C{x:i64;inc(){this.x++;}} function f(b:bool){let c=C(0);let a=c;if(b){c=C(1);}a.inc();print(c.x);}",
		"interface A{x:i64}class C{y:i64;x:i64}function f(){let c=C(0,42);let a:A=c;print(a.x);}",
		"function dot<T extends i32 | f32>(x:T,y:T):T{return x*y;}function main(){dot<i32>(6,7);}",
		"function f<T>(x:Fn<T>):T?{return None;} function main(){f(()=>{});}",
		"function main(){let x=2;let f=()=>{let x=x+1;return ()=>x;};print(f()());}",
		"function main(){let a:i64|string=42;print(match(a){x:i64=>x,_:string=>0});}",
		"struct A{v:string}native bad():A;",
		"struct A{x:i32;y:f64}native take(v:A):i64;",
		"function main(){let q=channel<i64>(1);select {case send(q,1)=>1,default=>0};}",
		"function main(){let x=1;x++",
		"type A=i64" + strings.Repeat("?", 1100),
	} {
		f.Add(src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 8192 {
			t.Skip()
		}
		p := newProgram()
		defer p.close()
		defer func() {
			if v := recover(); v != nil {
				if d, ok := v.(syntax.Diagnostic); ok && d.File == "<source>" && d.Line > 0 && d.Column > 0 && !strings.HasPrefix(d.Message, "invalid IR") {
					return
				}
				t.Fatalf("internal checker error: %v", v)
			}
		}()
		p.parse(src)
		p.check()
		for _, fn := range p.funcs {
			fn.generate(0)
			fn.generate(1)
		}
	})
}
