package main

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

func countOperation(f *fn, k opcode) int {
	n := 0
	for _, o := range f.ops {
		if o.k == k {
			n++
		}
	}
	return n
}
func TestScalarReplacement(t *testing.T) {
	isolate(t)
	for _, kind := range []string{"struct", "class"} {
		for _, tier := range []string{"0", "1"} {
			t.Run(kind+tier, func(t *testing.T) {
				t.Setenv("TYGO_TIER", tier)
				p := compileSource(t, fmt.Sprintf(`
 %[1]s Counter {
    n:i32;inc(x:i32):i32{this.n=this.n+x;return this.n;}
    get value():i32{return this.n;}
    set value(x:i32){this.n=x;}
 }
 function main(initial:i32,delta:i32,steps:i64):i32{
    let a=Counter(initial);
    let b=Counter(delta);
    for(let i=0;i<steps;i++){
       let v=a.inc(delta);
       if(i%%2==0){b.value+=v;}else{a.n+=b.value;}
       if(i>100){break;}
    }
    return a.value+b.value;
 }`, kind))
				f := p.funcs["main"]
				for _, k := range []opcode{"method", "get", "set", "record"} {
					if countOperation(f, k) != 0 {
						t.Fatal("unexpected object operation", f.formatIR())
					}
				}
				rng := rand.New(rand.NewPCG(775, 666))
				for range 500 {
					x, y, n := int32(rng.Uint32()), int32(rng.Uint32()), rng.IntN(130)
					a, b := x, y
					for i := 0; i < n; i++ {
						a += y
						if i%2 == 0 {
							b += a
						} else {
							a += b
						}
						if i > 100 {
							break
						}
					}
					got := p.run("main", []val{intValue(int(x)), intValue(int(y)), intValue(n)})
					if got.bits != uint64(a+b) {
						t.Fatalf("got %d expected %d from %d %d %d", int64(got.bits), a+b, x, y, n)
					}
				}
			})
		}
	}
}
func TestPreserveAllocations(t *testing.T) {
	isolate(t)
	const src = `
 class A {
   n:i64;
   div(d:i64):i64{return this.n/d;}
   escape():A{return this;}
   inc(){this.n++;}
   put(out:Channel<i64>){this.n++;send(out,this.n);}
 }
 class Derived extends A{inc(){this.n+=2;}}
 class Special{n:i64;constructor(n:i64){this.n=n*2;}}
 function escapedAlias():i64{let a=A(3);let other=a;let f=fn(){other.inc();};f();return a.n;}
 function capture():i64{let a=A(1);let f=fn(){a.inc();};f();return a.n;}
 function constructorCall():i64{let a=Special(4);return a.n;}
 function virtual():i64{let a:A=Derived(7);a.inc();return a.n;}
 function escape():i64{let a=A(8);let v=a.escape();v.inc();return a.n;}
 function launch():i64{let q=channel<i64>(0);let a=A(9);coro a.put(q);return recv(q);}
 function rebind():i64{let a=A(10);a=A(11);a.inc();return a.n;}
 function fail():i64{let a=A(1);return a.div(0);}
 `
	p := compileSource(t, src)
	for name, want := range map[string]uint64{"escapedAlias": 4, "capture": 2, "constructorCall": 8, "virtual": 9, "escape": 9, "launch": 10, "rebind": 12} {
		if countOperation(p.funcs[name], "record") == 0 {
			t.Fatal("missing necessary record in", name)
		}
		for range 12 {
			if got := p.execute(name); got.bits != want {
				t.Fatal(name, got, want)
			}
		}
	}
	for range 12 {
		rejects(t, func() { p.execute("fail") }, "division by zero")
	}
}
func TestStackFrameBoundary(t *testing.T) {
	isolate(t)
	for _, size := range []int{15, 16, 17, 18, 31, 32, 33, 63, 64, 65} {
		var src strings.Builder
		src.WriteString("function f(n:number):number{")
		for i := range size {
			fmt.Fprintf(&src, "let x%d:number=n+%d;", i, i)
		}
		fmt.Fprintf(&src, "return x%d;}", size-1)
		p := compileSource(t, src.String())
		for range 12 {
			r := p.run("f", []val{{ref: int64(17)}})
			if r.ref != int64(16+size) {
				t.Fatal(size, r)
			}
		}
	}
}

func TestRecordReassignment(t *testing.T) {
	isolate(t)
	for _, kind := range []string{"class", "struct"} {
		p := compileSource(t, fmt.Sprintf(`
		%s A{x:i64;inc(){this.x++;}}
		function choose(flag:bool):i64 {
			let a=A(1);
			if(flag){a=A(2);}
			return a.x;
		}
		function rebind(a:A,flag:bool):i64{
			a.inc();
			if(flag){a=A(4);}
			return a.x;
		}
		function repeated():i64{
			let a=A(0);
			let s=0;
			for(let i=0;i<3;i++){a.inc();s+=a.x;a=A(i+10);}
			return s+a.x;
		}
		function replace():i64{
		    let a=A(1);
		    a.inc();
		    let x=a.x;
		    a=A(2);
		    return x+a.x;
		}
		function main(){
			assert(choose(false)==1 && choose(true)==2);
			assert(repeated()==36 && replace()==4);
			let obj=A(0);
			assert(rebind(obj,false)==1 && rebind(obj,true)==4);
			assert(obj.x==%d);
		}`, kind, map[string]int{"struct": 0, "class": 2}[kind]))
		for range 16 {
			p.execute("main")
		}
	}
}

func TestLocalAliases(t *testing.T) {
	isolate(t)
	const src = `
	class A{n:i32;inc(v:i32){this.n+=v;}}
	struct B{n:i32;inc(v:i32){this.n+=v;}}
	function fast(x:i32,delta:i32,steps:i64):i32{
		let a=A(x);
		let b=a;
		let c=b;
		let d=a;
		for(let i=0;i<steps;i++){
			if(i%3==0){b.inc(delta);}else{c.n+=1;}
			if(i%7==2){let e=d;e.inc(c.n);}
		}
		return a.n+b.n+c.n+d.n;
	}
	function published():i32{
		let a=A(1);let b=a;let q=channel<A>(1);send(q,b);
		let received=recv(q);
		received.inc(41);
		return a.n;
	}
	function mutable():i32{
		let a=A(1);let b=a;b.inc(3);b=A(6);b.inc(1);
		return a.n*10+b.n;
	}
	function copies():i32{
		let a=B(1);let b=a;b.inc(2);let c=b;c.inc(3);
		return a.n*100+b.n*10+c.n;
	}
	`
	for _, tier := range []string{"0", "1", "auto"} {
		t.Setenv("TYGO_TIER", tier)
		p := compileSource(t, src)
		f := p.funcs["fast"]
		for _, k := range []opcode{"copy", "record", "get", "set", "method"} {
			if countOperation(f, k) > 0 {
				t.Fatal(f.formatIR())
			}
		}
		rng := rand.New(rand.NewPCG(9852, 1129))
		for range 500 {
			x, y, n := int32(rng.Uint32()), int32(rng.Uint32()), rng.IntN(320)
			want := x
			for i := range n {
				if i%3 == 0 {
					want += y
				} else {
					want++
				}
				if i%7 == 2 {
					want += want
				}
			}
			got := p.run("fast", []val{intValue(int(x)), intValue(int(y)), intValue(n)})
			if got.bits != uint64(want*4) {
				t.Fatalf("tier %s got %d want %d", tier, int32(got.bits), want*4)
			}
		}
		for name, want := range map[string]uint64{"published": 42, "mutable": 47, "copies": 136} {
			if countOperation(p.funcs[name], "record") == 0 {
				t.Fatal(name)
			}
			for range 12 {
				if got := p.execute(name); got.bits != want {
					t.Fatalf("%s got %d want %d", name, got.bits, want)
				}
			}
		}
	}
}

func TestReferenceNarrowing(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	interface Named {n:i64;inc();}
	interface Counter {inc();n:i64;}
	class Base{pad:bool;n:i64;inc(){this.n++;}}
	class Two extends Base{inc(){this.n+=2;}}
	struct Copy{n:i64;inc(){this.n++;}}
	function alias():i64{
		let actual=Base(false,0);
		let x:Named=actual;
		let y:Counter=x;
		y.n=5;
		x.inc();
		return actual.n;
	}
	function fields(v:Base):i64{
		let x:Named=v;
		x.n+=20;
		let {n:a}=x;
		let b=match(x){{n}=>n};
		x.inc();
		return a+b+x.n;
	}
	function virtual(v:Base):i64{
		let i:Named=v;
		i.inc();
		return i.n;
	}
	function dynamic():i64{
		let a=Base(true,0);
		let b=Two(false,0);
		let current:Named=a;
		for(let i=0;i<1000;i++){
			if(i%2==0){current=a;}else{current=b;}
			current.inc();
		}
		return a.n+b.n;
	}
	function byValue():i64{
		let a=Copy(2);
		let i:Named=a;
		i.inc();
		return a.n*10+i.n;
	}
	function main(){
		assert(alias()==6&&byValue()==23);
		assert(virtual(Base(false,1))==2);
		assert(virtual(Two(false,1))==3);
		assert(fields(Base(true,1))==64);
		assert(fields(Two(false,1))==65);
		assert(dynamic()==1500);
	}
	`)
	if countOperation(p.funcs["alias"], "record") != 0 {
		t.Fatal(p.funcs["alias"].formatIR())
	}
	for _, name := range []string{"dynamic", "virtual", "byValue"} {
		f := p.funcs[name]
		if len(f.direct) != 0 || countOperation(f.optimize(), "method") != 1 {
			t.Fatal(f.formatIR())
		}
	}
	for range 16 {
		p.execute("main")
	}
}
