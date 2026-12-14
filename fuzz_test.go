package main

import (
	"fmt"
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
				if _, ok := v.(syntax.Diagnostic); ok && !strings.Contains(fmt.Sprint(v), "invalid IR") {
					return
				}
				if s, ok := v.(string); ok && (strings.HasPrefix(s, "unsupported C ABI") || strings.Contains(s, "has no fixed value layout")) {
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
