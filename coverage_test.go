package main

import (
	"math/rand/v2"
	"testing"
)

func TestPatternCoverage(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 struct State{ready:bool; n:i64?;}
 function selectValue(s:State):i64 {
  return match(s) {
    {ready:false}=>-1,
    {n:Some(v)} if v>3=>v+1,
    {n:Some(v),ready:true}=>v,
    {ready:true,n:None}=>0
  };
 }
 class Flag{set:bool;}
 function mutate(f:Flag):bool{ f.set=false; return false; }
 function snapshot(f:Flag):i64 {
   return match(f){
    {set:true} if mutate(f)=>0,
    {set:false}=>1,
    {set:true}=>2
   }
 }
 function main(){
   assert(selectValue(State(false,Some(7)))==-1);
   assert(selectValue(State(true,Some(1)))==1);
   assert(selectValue(State(true,Some(4)))==5);
   assert(selectValue(State(true,None))==0);
   let flag=Flag(true);
   assert(snapshot(flag)==2 && !flag.set);
 }
 `)
	for range 20 {
		p.execute("main")
	}
	for _, test := range []struct{ arms, msg string }{
		{"{a:true}=>1,{a:false,b:Some(_)}=>2", "non-exhaustive"},
		{"{a:true}=>1,{a:false}=>2,{b:None}=>3", "unreachable"},
		{"{b:Some(true)}=>1,{b:Some(false)}=>2,{b:Some(_)}=>3,_=>4", "unreachable"},
		{"{a:true,b:None}=>1,{b:None,a:true}=>2,_=>3", "unreachable"},
		{"{b:Some(_),b:None}=>1,_=>0", "duplicate pattern field"},
		{"{b:None(v)}=>1,_=>0", "unexpected payload"},
	} {
		rejects(t, func() {
			compileSource(t, "struct R{a:bool;b:bool?}function f(x:R):i64{return match(x){"+test.arms+"}}")
		}, test.msg)
	}
}

func TestCoverageDifferential(t *testing.T) {
	rng := rand.New(rand.NewPCG(45, 28))
	for range 1000 {
		var c coverage
		var assigned [64]bool
		for range 12 {
			mask, bits := rng.IntN(64), rng.IntN(64)
			guard := rng.IntN(3) == 0
			var tests []testPath
			for i := range 6 {
				if mask&(1<<i) != 0 {
					tests = append(tests, testPath{string(rune('a' + i)), bits >> i & 1})
				}
			}
			useful, exhaustive := false, true
			for i, yes := range assigned {
				if !yes && i&mask == bits&mask {
					useful = true
					assigned[i] = !guard
				}
				exhaustive = exhaustive && assigned[i]
			}
			if c.add(tests, guard) != useful || (c.root == complete) != exhaustive {
				t.Fatalf("incorrect coverage for mask=%b value=%b", mask, bits)
			}
		}
	}
}
