package main

import (
	"runtime"
	"runtime/metrics"
	"sync/atomic"
	"testing"
	"weak"
)

func TestHeapRoots(t *testing.T) {
	isolate(t)
	var observed atomic.Pointer[weak.Pointer[obj]]
	provide("std/test", "watch<T>(x:T):void", func(_ *task, _ []string, x []val) val {
		ptr := weak.Make(x[0].ref.(*obj))
		observed.Store(&ptr)
		return val{}
	})
	provide("std/test", "gone():bool", func(_ *task, _ []string, x []val) val {
		return boolean(observed.Load().Value() == nil)
	})
	t.Cleanup(func() {
		delete(library, qualify("std/test", "watch"))
		delete(library, qualify("std/test", "gone"))
	})
	const src = `
 import {watch, gone} from "std/test";
 class Cell {n:i64; next:Cell?;}
 struct Pair {x:Cell; y:i32;}
 function newCell():Cell{
    let cell=Cell(42,None);
    cell.next=Some(cell);
    watch(cell);
    return cell;
 }
 function makeClosure():Fn<i64>{
    let x = newCell();
    return fn():i64{return x.n;};
 }
 function assertGone(){
    gc();gc();
    assert(gone());
 }
 function discard(x:Cell){
    assert(x.n==42);
    gc();gc();
    assert(gone());
 }
 function lastUse(){
    discard(newCell());
 }
 function local(){
    let x=newCell();
    gc();
    assert(!gone());
    assert((x.next?.n??0)==42);
    gc();gc();
    assert(gone());
 }
 function arrayRoot(){
    let a=array<Pair>(4,Pair(newCell(),3));
    gc();
    assert(!gone());
    assert(a[2].x.n==42);
    assertGone();
 }
 function capture(){
    let f=makeClosure();
    gc();
    assert(!gone());
    assert(f()==42);
    assertGone();
 }
 function shadowed(){
    let x=newCell();
    let f=()=>((x:i64)=>x+5);
    assertGone();
    assert(f()(37)==42);
 }
 function transitive(){
    let x=newCell();
    let f=()=>()=>x.n;
    gc();
    assert(!gone());
    let g=f();
    gc();
    assert(!gone());
    assert(g()==42);
    assertGone();
 }
 function channelRoot(){
    let a=channel<Cell>(1);
    send(a,newCell());
    gc();
    assert(!gone());
    assert(recv(a).n==42);
    assertGone();
 }
 function parked(a:Channel<i64>,b:Channel<i64>){
    let x=newCell();
    send(a,1);
    recv(b);
    assert(x.n==42);
 }
 function suspended(){
    let a=channel<i64>(0);
    let b=channel<i64>(0);
    coro parked(a,b);
    recv(a);
    gc();
    assert(!gone());
    send(b,1);
 }
 `
	for _, tier := range []string{"0", "1"} {
		t.Run(tier, func(t *testing.T) {
			t.Setenv("TYGO_TIER", tier)
			p := compileSource(t, src)
			for _, name := range []string{"local", "lastUse", "arrayRoot", "capture", "shadowed", "transitive", "channelRoot", "suspended"} {
				t.Run(name, func(t *testing.T) {
					p.execute(name)
					runtime.GC()
					runtime.GC()
					if observed.Load().Value() != nil {
						t.Fatal("cycle survived after invocation")
					}
				})
			}
		})
	}
}

func TestConcurrentHeap(t *testing.T) {
	isolate(t)
	const src = `
 class Node {n:i64; prev:Node?;}
 function makeChain(i:i64):Node{
    let node=Node(i,None);
    for(let j=0;j<20;j++){
       node=Node(i+j,Some(node));
    }
    return node;
 }
 function work(out:Channel<Node>,n:i64){
    for(let i=0;i<n;i++){
      let root=makeChain(i);
      let k=0;
      for(let j=0;j<1500;j++){k=k+j;}
      assert(k==1124250);
      send(out,root);
    }
 }
 function run(n:i64):i64{
    let out=channel<Node>(4);
    for(let i=0;i<8;i++){coro work(out,n);}
    let total=0;
    for(let i=0;i<8*n;i++){
      let x=recv(out);
      for(let j=0;j<20;j++){
        let y=x.prev??x;
        assert(x.n==y.n+1||j==19&&x.n==y.n);
        x=y;
      }
      total=total+x.n;
    }
    return total;
 }
 `
	p := compileSource(t, src)
	read := func() [3]uint64 {
		s := []metrics.Sample{{Name: "/gc/cycles/automatic:gc-cycles"}, {Name: "/gc/heap/allocs:bytes"}, {Name: "/gc/heap/live:bytes"}}
		metrics.Read(s)
		return [3]uint64{s[0].Value.Uint64(), s[1].Value.Uint64(), s[2].Value.Uint64()}
	}
	runtime.GC()
	start := read()
	const n = 200
	for batch := range 5 {
		got := p.run("run", []val{intValue(n)})
		if got.bits != 8*n*(n-1)/2 {
			t.Fatal("lost reachable node", got)
		}
		runtime.GC()
		now := read()
		t.Logf("batch=%d cumulativeAutomaticCycles=%d cumulativeAllocatedBytes=%d liveBytesAfterForcedGC=%d", batch+1, now[0]-start[0], now[1]-start[1], now[2])
	}
}
