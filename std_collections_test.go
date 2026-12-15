//go:build !minimal && !tygo_no_collections

package main

import (
	"testing"
)

func TestCollections(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 import {list,push,pop,toArray,map,insert,lookup,remove,mapSize,keys} from "std/collections";
 struct Position {x:i32;y:i32;}
 class Entry {n:i64;}
 function fill():List<Position>{
   let a=list<Position>();
   for(let i=0;i<1000;i++){push(a,Position(i32(i),2));}
   return a;
 }
 function main(){
   let a=fill();
   let snapshot=toArray(a);
   a[0].x=4;
   assert(length(a)==1000&&snapshot[0].x==0&&a[0].x==4);
   let e=Entry(9);
   let entries=list<Entry>();
   push(entries,e);
   e.n=7;
   assert((pop(entries)?.n??0)==7);
   let d:Map<i64,i32?>=map();
   assert(match(insert(d,-2,None)){None=>true,_=>false});
   insert(d,0,Some(3));
   assert(match(lookup(d,-2)){Some(None)=>true,_=>false});
   let k=keys(d);
   assert(k[0]==-2 && k[1]==0 && mapSize(d)==2);
   assert(((remove(d,0)??None)??0)==3);
 }
 `)
	a := p.execute("fill").ref.(*array)
	if len(a.data) != 8000 || len(a.values) != 0 || a.format.stride != 8 {
		t.Fatal("list was boxed")
	}
	for range 10 {
		p.execute("main")
	}
	rejects(t, func() { compileSource(t, `import {map} from "std/collections";function f(){map<f32,string>();}`) }, "invalid map key")
}
