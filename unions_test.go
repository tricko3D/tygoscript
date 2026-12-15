package main

import "testing"

func TestUnionAssignments(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	type Input = i64 | string | bool;
	struct Box{v:Input;}
	interface Named{name:string;}
	class Label{name:string;}
	struct Pair<T>{a:T;b:T;}
	function show<T>(v:T):T{return v;}
	function parse(v:Input):i64 {
		return match(v) {
			n:i64 if n>0 => n,
			_:i64 => -1,
			text:string => len(text),
			flag:bool => match(flag){true=>1,false=>0}
		};
	}
	function wrap(v:i64):Input{return v+1;}
	function maybe(flag:bool):Input{return match(flag){true=>"ok", false=>42};}
	function relay(q:Channel<Input>){send(q,"first");select { case send(q,true)=>0 };}
	function main(){
		let u:Input=1+2;
		assert(parse(u)==3);
		u=false;
		assert(parse(u)==0 && parse(-2)==-1 && parse("abc")==3);
		assert(parse(wrap(6))==7);
		assert(parse(maybe(false))==42 && parse(maybe(true))==2);
		let box=Box("first");
		assert(parse(box.v)==5);
		box.v=5;
		let xs=array<Input>(3,false);
		put(xs,0,"zero");
		xs[1]=7;
		assert(parse(xs[0])==4 && parse(xs[1])==7 && parse(xs[2])==0);
		let opt:Input?=Some(true);
		assert(parse(opt??"empty")==1);
		let fallback:Input?=None;
		assert(parse(fallback??"empty")==5);
		let q=channel<Input>(0);
		coro relay(q);
		assert(parse(recv(q))==5);
		assert(parse(recv(q))==1);
		assert(parse(show<Input>("ok"))==2);
		let small:i8|string=127;
		assert(match(small){n:i8=>n==127, _:string=>false});
		let op:Fn<i64,i64>|bool=x=>x+5;
		assert(match(op){f:Fn<i64,i64>=>f(3)==8,_:bool=>false});
		let rec:Named | i64=Label("label");
		assert(match(rec){n:Named=>n.name=="label",_:i64=>false});
		let tag:i64?|string=None;
		assert(match(tag){maybe:i64?=>(maybe??7)==7,_:string=>false});
		let tuple:Pair<i64>|bool=Pair<i64>(1,2);
		assert(match(tuple){pair:Pair<i64>=>pair.a+pair.b==3,_:bool=>false});
		let explicit:i64|i64=Right(4);
		assert(match(explicit){Left(n)=>false,Right(n)=>n==4});
		let nested:string|(i64|bool)=Right(true);
		assert(match(nested){Left(_)=>false,Right(n:i64)=>false,Right(v:bool)=>v});
	}`)
	for range 12 {
		p.execute("main")
	}
}

func TestUnionRejections(t *testing.T) {
	for _, test := range []struct{ source, msg string }{
		{"function f(){let x:i64|i64=1;}", "ambiguous union"},
		{"interface A{x:i64;}interface B{y:i64;}struct C{x:i64;y:i64;}function f(){let x:A|B=C(1,2);}", "ambiguous union"},
		{"function f(x:bool|string):i64{return match(x){b:bool=>1};}", "non-exhaustive"},
		{"function f(x:i64|bool):i64{return match(x){s:string=>len(s),_=>1};}", "no union alternative"},
		{"function f(x:i64):i64{return match(x){v:i64=>v};}", "typed pattern requires a union"},
		{"function f(x:i64|i64):i64{return match(x){v:i64=>v};}", "ambiguous union"},
		{"function f(x:i64|bool):i64{return match(x){v:i64=>v,Left(_)=>1,_=>0};}", "unreachable pattern"},
		{"function f(x:i64|bool):i64{return match(x){v:i64 if v>0=>v,_:bool=>0};}", "non-exhaustive"},
		{"function f(x:i64|bool):i64{return match(x){v:i64=>false,_:bool=>0};}", "expected"},
		{"function f(){let x:i64|string=false;}", "expected"},
		{"function f(){let x:i8|string=128;}", "outside i8"},
	} {
		rejects(t, func() { compileSource(t, test.source) }, test.msg)
	}
}
