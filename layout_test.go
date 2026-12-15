package main

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNestedLayout(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 struct Point { x: f32; y: f32; }
 struct Item { id:i8; p:Point; n:f64; flag:bool; }
 struct Sample { point:Point?; n:number; name:string; }
 class Box { i:i64; }
 function main(){
   assert(sizeOf<Item>()==32);
   assert(sizeOf<Point?>()==12);
   assert(sizeOf<number>()==16);
   let a=array<Item>(4);
   a[0]=Item(-2,Point(1.0,2.0),3.0,true);
   a[3]=a[0];
   a[3].p.x += 1.0;
   assert(a[0].p.x==1.0 && a[3].p.x==2.0 && a[3].id == -2 && a[0].flag);
   let b=array<number>(3);
   b[1]=9223372036854775807;
   b[2]=b[1]+1;
   assert(b[0]==0 && b[1]<b[2]);
   let c=array<Option<i64?>>(3);
   c[0]=Some(None);
   c[1]=Some(Some(-5));
   assert(((c[0] ?? Some(0)) ?? 1)==1);
   assert(((c[1] ?? Some(0)) ?? 1)==-5);
   assert(((c[2] ?? Some(0)) ?? 1)==0);
   let d=array<Sample>(2);
   assert(d[0].name=="" && (d[0].point?.x ?? -1.0)==-1.0 && d[0].n==0);
   d[0]=Sample(Some(Point(3.0,4.0)),1.0,"test");
   assert((d[0].point?.x ?? 0.0)==3.0);
   let box=Box(2);
   let boxes=array<Box>(3,box);
   boxes[1].i=5;
   assert(length(boxes)==3 && boxes[0].i==5 && boxes[2].i==5);
   let xs=array<Box?>(4);
   xs[1]=Some(box);
   assert((xs[0]?.i??-1)==-1 && (xs[1]?.i??0)==5);
   let zero:Option<Option<Box>>=Some(None);
   let bare:Option<Option<Box>>=None;
   assert(match(zero) { Some(None)=>true, Some(Some(_))=>false, None=>false });
   assert(match(bare) { Some(_)=>false, None=>true });
 }`)
	for range 10 {
		p.execute("main")
	}
	l := p.layout("Item")
	if l.stride != 32 || l.alignment != 8 || l.columns[1].offset != 4 || l.columns[2].offset != 16 || l.columns[3].offset != 24 {
		t.Fatal(l)
	}
	for _, item := range []struct {
		name   string
		stride int
	}{{"Item", 32}, {"Option<Point>", 12}, {"number", 16}, {"Option<Option<i64>>", 24}} {
		a := p.allocateArray(item.name, 9, nil)
		if len(a.data) != item.stride*9 || a.values != nil {
			t.Errorf("%s unexpected representation", item.name)
		}
	}
	rejects(t, func() { p.layout("Sample") }, "no fixed value layout")
	rejects(t, func() { p.layout("bool").load([]byte{2}) }, "invalid boolean")
	rejects(t, func() { compileSource(t, "class Box {} function f(){let boxes=array<Box>(5);}") }, "initializer")
	rejects(t, func() { p.allocateArray("Item", 1<<60, nil) }, "invalid array length")
}
func TestNativeContracts(t *testing.T) {
	isolate(t)
	for _, sig := range []string{"class C{} native use(c:C):i64;", "struct S{ name:string; } native use():S;", "native use():number;", "native use():i64?;", "struct S{} native use():S;"} {
		rejects(t, func() { compileSource(t, sig) }, "unsupported C ABI")
	}
	dylib := filepath.Join(t.TempDir(), "plugin.dylib")
	arch := map[string]string{"arm64": "arm64", "amd64": "x86_64"}[runtime.GOARCH]
	if b, err := exec.Command("clang", "-arch", arch, "-Wall", "-Wextra", "-Werror", "-dynamiclib", "host/plugin.c", "-o", dylib).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	p := compileSource(t, fmt.Sprintf(`
 native absent():string from %[1]q "absent";
 native missing():string from %[1]q "missing";
 native tail(s:string):string from %[1]q "tail";
 native unbound():f32;
 native gone():f32 from "/tygoscript/does-not-exist" "gone";
 function testMissing(){missing();}
 function testAbsent(){absent();}
 function testNUL(){tail("abc\x00def");}
 function testUnbound(){unbound();}
 function testGone(){gone();}
 function testValid(){assert(tail("abc")=="bc");}
 `, dylib))
	for i := 0; i < 2; i++ {
		for name, msg := range map[string]string{"Missing": "string result is null", "Absent": "absent", "NUL": "embedded NUL", "Unbound": "unbound native function", "Gone": "does-not-exist"} {
			rejects(t, func() { p.execute("test" + name) }, msg)
		}
		p.execute("testValid")
	}
	p.close()
}

func TestLayoutDAG(t *testing.T) {
	isolate(t)
	src := "struct D0{x:i64;}\n"
	for i := 1; i <= 63; i++ {
		src += fmt.Sprintf("struct D%d{a:D%d;b:D%d;}\n", i, i-1, i-1)
	}
	p := compileSource(t, src+"function main():i64{return sizeOf<D45>();}")
	if got := p.execute("main"); got.bits != 1<<48 {
		t.Fatal(got)
	}
	if !p.defaultable("D45") {
		t.Fatal("missing default")
	}
	l := p.layout("D45")
	if &l.columns[0].value.columns[0] != &l.columns[1].value.columns[0] {
		t.Fatal("repeated layout expanded")
	}
	rejects(t, func() { compileSource(t, src+"function f(){sizeOf<D63>();}") }, "size overflow")
	rejects(t, func() { compileSource(t, src+"native huge(v:D45):void;") }, "unsupported C ABI record")
	rejects(t, func() { compileSource(t, src+"native combined(a:D12,b:D12):void;") }, "ABI limit")
}

func TestNativeDescriptorDepth(t *testing.T) {
	isolate(t)
	src := "struct D000{x:i8;}\n"
	for i := 1; i < maxABIDepth; i++ {
		src += fmt.Sprintf("struct D%03d{x:D%03d;}\n", i, i-1)
	}
	m := compileSource(t, src)
	name := fmt.Sprintf("D%03d", maxABIDepth-1)
	if !m.requiresHandle(name) || m.layout(name).stride != 1 || m.layout(name).depth != maxABIDepth+1 {
		t.Fatal("unexpected ABI depth classification")
	}
	rejects(t, func() { must(m.abi(name)) }, "unsupported C ABI record")
}
