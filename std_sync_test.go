//go:build !minimal && !tygo_no_sync && !tygo_no_collections

package main

import "testing"

func TestConcurrentCollections(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 import {latch,done,wait,tryLock,yield,workers} from "std/sync";
 import {list,map,push,insert,lookup,mapSize,keys,toArray} from "std/collections";
 function record(n:i64,m:Map<i64,string>,a:List<i64>,gate:Latch){
  insert(m,n,"value");
  push(a,n);
  yield();
  done(gate);
 }
 function main(){
   let a=list<i64>();
   let m=map<i64,string>();
   let g=latch(400);
   let l=mutex();
   assert(workers()>=1&&tryLock(l)&&!tryLock(l));
   unlock(l);
   for(let i=0;i<400;i++){coro record(i,m,a,g);}
   let partial=toArray(a);
   assert(length(partial)<=400);
   gc();
   wait(g);
   wait(g);
   assert(mapSize(m)==400&&length(a)==400);
   assert((lookup(m,101)??"missing")=="value");
   let k=keys(m);
   for(let j=0;j<400;j++){assert(k[j]==j);}
 }
 function extra(){done(latch(0));}
 function broken(){wait(latch(1));}
 `)
	for range 5 {
		p.execute("main")
	}
	rejects(t, func() { p.execute("extra") }, "already open")
	rejects(t, func() { p.execute("broken") }, "deadlock")
}
