package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

func TestNativeClassProjection(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_TIER", "1")
	rng := rand.New(rand.NewPCG(1235, 88234))
	for _, typ := range []string{"i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "bool", "f32", "f64"} {
		t.Run(typ, func(t *testing.T) {
			p := compileSource(t, fmt.Sprintf(`
    class Cell {
      label:string;
      a:%[1]s;
      b:%[1]s;
      replace(n:%[1]s):%[1]s{let old=this.a;this.a=this.b;this.b=n;return old;}
    }
    function move(c:Cell,v:%[1]s):%[1]s{return c.replace(v);}
   `, typ))
			f := p.funcs["move"]
			if f.access == nil || f.access.slot != 0 || f.access.fields != 6 || f.access.mutable != 6 || !f.access.write || len(f.inline) != 1 {
				t.Fatal("wrong field plan", f.access)
			}
			x := &obj{kind: "Cell", fields: []val{stringValue("keep"), {}, {}}}
			img := f.compile(false)
			frame := make([]uint64, f.frameSize()*2)
			a, b := uint64(0), uint64(0)
			for range 500 {
				v := canonicalBits(typ, rng.Uint64())
				if typ == "bool" {
					v &= 1
				} else if typ == "f32" {
					v &= math.MaxUint32
				}
				frame[1] = v
				pc, remaining := step(img.base, 0, frame, 500, f.access, []any{x})
				if f.ops[pc].k != "return" || remaining != 500 || frame[f.ops[pc].a] != a {
					t.Fatal("failed to execute native method", pc, remaining, frame, a)
				}
				a, b = b, v
				if x.get(1).bits != a || x.get(2).bits != b || x.get(0).ref != "keep" {
					t.Fatal("corrupt fields", x.fields)
				}
			}
			x.fields[1] = stringValue("invalid")
			rejects(t, func() { step(img.base, 0, frame, 500, f.access, []any{x}) }, "managed field")
			x.set(1, val{})
		})
	}
}

func TestClassStepBoundaries(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_TIER", "1")
	p := compileSource(t, `
 class Cell{value:i64;inc(){this.value++;}}
 function update(x:Cell,steps:i64):i64{for(let i=0;i<steps;i++){x.inc();}return x.value;}
 `)
	f := p.funcs["update"]
	img := f.compile(false)
	state := make([]uint64, 2*f.frameSize())
	state[1] = 30
	x := &obj{kind: "Cell", fields: []val{{}}}
	var pc int
	for n := range 10 {
		var ticks uint32
		pc, ticks = step(img.base, img.entries[pc], state, 3, f.access, []any{x})
		if f.ops[pc].k != "jmp" || ticks != 0 || x.get(0).bits != uint64(n*13+3) {
			t.Fatalf("step %d pc %d ticks %d value %d", n, pc, ticks, x.get(0).bits)
		}
		x.set(0, intValue((n+1)*13))
		pc = f.ops[pc].d
	}
	pc, _ = step(img.base, img.entries[pc], state, 3, f.access, []any{x})
	if f.ops[pc].k != "return" || state[f.ops[pc].a] != 130 {
		t.Fatal(pc, state)
	}
}

func TestClassProjectionGuards(t *testing.T) {
	isolate(t)
	var fields strings.Builder
	for i := range 33 {
		fmt.Fprintf(&fields, "f%d:i64;", i)
	}
	p := compileSource(t, "class Big{"+fields.String()+"}"+`
 function edge(x:Big){x.f31=7;x.f32=42;}
 interface Value{value:i64;inc();}
 class Base{value:i64;inc(){this.value++;}}
 class Derived extends Base {inc(){this.value+=2;}}
 class Special {name:string;value:i64;
   tick(){this.value+=1;}
   fail(n:i64){this.value=42;this.value=123/n;}
 }
 function dispatch(x:Base):i64{x.inc();return x.value;}
 function viaInterface(x:Value):i64{x.inc();return x.value;}
 function replace(old:Special):i64{
    let x=old;
    for(let i=0;i<20;i++){x.tick();x=Special("new",i);x.tick();}
    return old.value*100+x.value;
 }
 function main(){
   assert(dispatch(Derived(9))==11);
   assert(viaInterface(Derived(4))==6);
   assert(replace(Special("original",1))==220);
 }
 `)
	for _, name := range []string{"dispatch", "viaInterface", "Special.fail"} {
		if len(p.funcs[name].inline) != 0 {
			t.Fatal("inlined unsafe call", name)
		}
	}
	for _, tier := range []policy{baseline, optimized} {
		for _, f := range p.funcs {
			f.machine.policy = tier
		}
		p.execute("main")
		x := &obj{kind: "Big", fields: make([]val, 33)}
		p.run("edge", []val{{ref: x}})
		if x.get(31).bits != 7 || x.get(32).bits != 42 {
			t.Fatal(x.fields)
		}
		y := &obj{kind: "Special", fields: []val{stringValue("name"), intValue(2)}}
		rejects(t, func() { p.run("Special.fail", []val{{ref: y}, {}}) }, "division by zero")
		if y.get(1).bits != 42 {
			t.Fatal("write lost on fault")
		}
	}
}

func TestClassCommunication(t *testing.T) {
	isolate(t)
	src := `
 class Token {text:string;}
 class Cell {
   token:Token;
   value:i64;
   inc(n:i64){this.value+=n;}
 }
 function worker(s:Cell,request:Channel<i64>,result:Channel<i64>){
   for(let i=0;i<1200;i++){
      let v=recv(request);
      assert(s.value==v);
      s.inc(3);
      send(result,s.value);
   }
 }
 function update(s:Cell,m:Mutex){
    for(let i=0;i<800;i++){lock(m);s.inc(1);unlock(m);}
 }
 function main(){
    let s=Cell(Token("alive"),0);
    let request=channel<i64>(0);let result=channel<i64>(0);
    coro worker(s,request,result);
    for(let i=0;i<1200;i++){
      send(request,i*5);
      assert(recv(result)==i*5+3);
      s.inc(2);
      if(i%200==0){gc();assert(s.token.text=="alive");}
    }
    let m=mutex();
    for(let i=0;i<4;i++){coro update(s,m);}
    update(s,m);
 }
 function run(s:Cell){
    let m=mutex();
    for(let i=0;i<4;i++){coro update(s,m);}
    update(s,m);
 }
 `
	for _, tier := range []string{"0", "1", "auto"} {
		t.Setenv("TYGO_TIER", tier)
		p := compileSource(t, src)
		p.execute("main")
		obj := &obj{kind: "Cell", fields: []val{{ref: &obj{kind: "Token", fields: []val{stringValue("alive")}}}, {}}}
		p.run("run", []val{{ref: obj}})
		if obj.get(1).bits != 4000 {
			t.Fatal(tier, obj.fields)
		}
	}
}
