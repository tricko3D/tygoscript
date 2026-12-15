package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strings"
	"testing"
)

type testInteger interface {
	int8 | int16 | int32 | int64 | uint8 | uint16 | uint32 | uint64
}

func kernelReference[T testInteger](x, y T, count int) T {
	for i := 0; i < count; i++ {
		y = y*3 + 1
		if y == 0 {
			y = 1
		}
		if (x&1) == 0 || x < y {
			x = (x*5 + 7) ^ y
		} else {
			x = x/y + x%y
		}
		if x >= y {
			x -= y
		} else if x != 0 {
			x += y * 2
		}
		if i%7 == 3 {
			x = ^x
			continue
		}
		x = x | T(i)
	}
	return x
}

func checkKernel[T testInteger](t *testing.T, typ string) {
	t.Helper()
	src := strings.ReplaceAll(`
 function mix(x:W,y:W):W{return (x*5+7)^y;}
 function kernel(x:W,y:W,n:i64):W {
   for(let i=0;i<n;i++){
     y=y*3+1;
     if(y==0){y=1;}
     if((x&1)==0||x<y){x=mix(x,y);}else{x=x/y+x%y;}
     if(x>=y){x-=y;}else if(x!=0){x+=y*2;}
     if(i%7==3){x=~x;continue;}
     x=x|W(i);
   }
   return x;
 }`, "W", typ)
	m := compileSource(t, src)
	if len(m.funcs["kernel"].inline) != 1 {
		t.Fatal("missing candidate")
	}
	rng := rand.New(rand.NewPCG(719, 902))
	for i := range 320 {
		x, y, n := T(rng.Uint64()), T(rng.Uint64()), rng.IntN(128)
		if i == 0 {
			x, y, n = T(1), T(0), 100003
		}
		want := kernelReference(x, y, n)
		for _, tier := range []policy{baseline, optimized} {
			for _, f := range m.funcs {
				f.machine.policy = tier
			}
			got := m.run("kernel", []val{{bits: uint64(x)}, {bits: uint64(y)}, {bits: uint64(n)}}).bits
			if got != uint64(want) {
				t.Fatalf("%s tier=%d x=%v y=%v n=%d got %x want %x", typ, tier, x, y, n, got, uint64(want))
			}
		}
	}
}
func TestControlFlowDifferential(t *testing.T) {
	isolate(t)
	checkKernel[int8](t, "i8")
	checkKernel[int16](t, "i16")
	checkKernel[int32](t, "i32")
	checkKernel[int64](t, "i64")
	checkKernel[uint8](t, "u8")
	checkKernel[uint16](t, "u16")
	checkKernel[uint32](t, "u32")
	checkKernel[uint64](t, "u64")
}
func TestOptimizedIR(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 class A { compute(x:i64):i64{return x*2+1;} }
 class B extends A { compute(x:i64):i64{return x*3+2;} }
 class C extends B {}
 function identity(x:f32):f32{return x;}
 function local(a:C,x:i64):i64{return a.compute(x);}
 function dynamic(a:A,x:i64):i64{return a.compute(x);}
 function dead():i64{let unused=5*6;return 3*(7+8);}
 function fail(x:i64):i64{let unused=5/x;return 0;}
 function main(){
   assert(local(C(),10)==32);
   assert(dynamic(C(),10)==32);
   assert(dynamic(A(),10)==21);
   assert(identity(2.5)==2.5);
   assert(dead()==45);
 }`)
	static := m.funcs["local"]
	if len(static.inline) != 1 || len(static.direct) != 1 {
		t.Fatal("sealed target not identified")
	}
	if d := m.funcs["dynamic"]; len(d.direct) != 0 || len(d.inline) != 0 {
		t.Fatal("unsafe devirtualization")
	}
	for _, o := range static.optimize().ops {
		if o.k == "method" {
			t.Fatal("call not inlined")
		}
	}
	constant := false
	for _, o := range m.funcs["dead"].optimize().ops {
		if o.k == "const" && o.imm == 45 {
			constant = true
		}
		if o.k == "*" || o.k == "+" {
			t.Fatal("arithmetic not propagated")
		}
	}
	if !constant {
		t.Fatal("missing folded result")
	}
	for range 20 {
		m.execute("main")
		rejects(t, func() { m.run("fail", []val{{}}) }, "division by zero")
	}
}

func TestInlineContinuation(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 function step(v:i64,k:i64):i64 { let a=7*v; let b=k*3; return a+b+1; }
 function get(x:i64):i64? {if(x==7){return None;}return Some(x);}
 function main():number{
  let total:number=0;
  let x=0;
  while(x<100){
   let i=get(x)??step(1,2);
   if(i%2==0){total+=number(step(i,x));}else{total+=number(step(x,i));}
   x++;
  }
  return total;
 }`)
	var want int64
	for x := int64(0); x < 100; x++ {
		i := x
		if x == 7 {
			i = 14
		}
		if i%2 == 0 {
			want += 7*i + 3*x + 1
		} else {
			want += 7*x + 3*i + 1
		}
	}
	for range 20 {
		if got := m.execute("main").ref; got != want {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestFloatingBranches(t *testing.T) {
	isolate(t)
	rng := rand.New(rand.NewPCG(46, 497))
	values := []float64{0, math.Copysign(0, -1), -1, 1, math.Inf(1), math.Inf(-1), math.MaxFloat64, math.SmallestNonzeroFloat64, math.NaN()}
	for range 15 {
		values = append(values, math.Float64frombits(rng.Uint64()))
	}
	for _, typ := range []string{"f32", "f64", "number"} {
		for k, op := range []string{"==", "!=", "<", ">", "<=", ">="} {
			m := compileSource(t, fmt.Sprintf("function cmp(x:%s,y:%s):bool{if(x%s y){return true;}return false;}", typ, typ, op))
			pack := func(x float64) val {
				if typ == "number" {
					return val{ref: x}
				}
				return val{bits: floatBits(typ, x)}
			}
			for _, left := range values {
				for _, right := range values {
					x, y := left, right
					if typ == "f32" {
						x, y = float64(float32(x)), float64(float32(y))
					}
					want := []bool{x == y, x != y, x < y, x > y, x <= y, x >= y}[k]
					for _, mode := range []policy{baseline, optimized} {
						m.funcs["cmp"].machine.policy = mode
						if got := m.run("cmp", []val{pack(x), pack(y)}).bits; got != boolean(want).bits {
							t.Fatalf("%s tier=%d %g%s%g got %d", typ, mode, x, op, y, got)
						}
					}
				}
			}
		}
	}
}

func TestTransitiveElimination(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
	function main(x:i64):i64 {
		let ignored=x*7+6;
		let a:i8=-1;
		let b:u8=255;
		if (a<0 && b>0) {
			return 6*7;
		}
		return x/0;
	}
	function folded(x:i64):i64 {
		let a:i8=-1;
		if (a>=0) {return x/0;}
		let dead=(x+1)*3;
		return 6*7;
	}
	function fault(x:i64):i64 { let dead=x/0; return 42; }
	`)
	for _, name := range []string{"main", "folded"} {
		f := m.funcs[name]
		for _, tier := range []policy{baseline, optimized} {
			f.machine.policy = tier
			if got := m.run(name, []val{intValue(1)}); got.bits != 42 {
				t.Fatal(name, tier, got)
			}
		}
	}
	f := m.funcs["folded"].optimize()
	if !f.verified {
		t.Fatal("unverified optimization")
	}
	var live []opcode
	for i, op := range f.ops {
		if f.reachable[i] && op.k != "nop" {
			live = append(live, op.k)
		}
	}
	if fmt.Sprint(live) != "[jmp const return]" {
		t.Fatal("retained dead code", live)
	}
	m.funcs["fault"].machine.policy = optimized
	rejects(t, func() { m.run("fault", []val{intValue(1)}) }, "division by zero")
}
