package main

import "testing"

func TestSharedValueIntegrity(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 struct Pair { a:i64; b:i64; }
 class Shared { name:string; samples:Array<Pair>; names:Array<string>; }
 function touch(s:Shared,n:i64,text:string){
   for(let i=0;i<200;i++){
     s.name=text;
     s.names[0]=text;
     s.samples[0]=Pair(n,n);
     let p=s.samples[0];
     let a=s.name;
     let b=s.names[0];
     assert(p.a==p.b && (a=="abc" || a=="xyz") && (b=="abc" || b=="xyz"));
   }
 }
 function main(){
   let s=Shared("abc",array<Pair>(1),array<string>(1,"abc"));
   for(let i=0;i<4;i++){ coro touch(s,i,"abc");coro touch(s,i+1,"xyz"); }
 }`)
	p.execute("main")
}

func TestValueDisplay(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 class Chain { private secret:string; name:string; tail:Chain?; }
 function cycle(): Chain { let x=Chain("hidden","start",None); x.tail=Some(x); return x; }
 function option():i64? {return Some(0);}
 function result():Result<i64,string>{return Err("oops");}
 function ary():Array<bool>{return array<bool>(2,true);}
 `)
	for name, want := range map[string]string{"cycle": `Chain{name: "start", tail: Some(<cycle>)}`, "option": "Some(0)", "result": `Err("oops")`, "ary": "[true, true]"} {
		if got := p.display(p.defs[name].ret, p.execute(name)); got != want {
			t.Fatalf("%s got %s want %s", name, got, want)
		}
	}
}
