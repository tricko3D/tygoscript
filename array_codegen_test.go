package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"testing"
)

func TestNativeArrayDifferential(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_TIER", "1")
	rng := rand.New(rand.NewPCG(3472, 99))
	for _, typ := range []string{"i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "bool", "f32", "f64"} {
		t.Run(typ, func(t *testing.T) {
			p := compileSource(t, fmt.Sprintf(`
 function update(x:Array<%[1]s>,i:i64,n:%[1]s):%[1]s {
   x[i]=n;
   return x[length(x)-i-1];
 }
 function read(x:Array<%[1]s>,i:i64):%[1]s{return x[i];}
`, typ))
			const count = 79
			a := p.allocateArray(typ, count, nil)
			width := a.format.stride
			v := val{ref: a}
			target := p.funcs["update"]
			if target.access == nil || target.access.slot != 0 || !target.access.write || target.access.width != width {
				t.Fatal("no native array", target.access)
			}
			img := target.compile(false)
			var memory [count]uint64
			var raw [8]byte
			for range 500 {
				bits := rng.Uint64()
				bits = canonicalBits(typ, bits)
				if typ == "bool" {
					bits &= 1
				}
				if typ == "f32" {
					bits &= math.MaxUint32
				}
				i := rng.IntN(count)
				memory[i] = bits
				result := p.run("update", []val{v, intValue(i), {bits: bits}})
				if result.bits != memory[count-i-1] {
					t.Fatalf("wrong bits %x expected %x", result.bits, memory[count-i-1])
				}
				binary.LittleEndian.PutUint64(raw[:], bits)
				if !bytes.Equal(raw[:width], a.data[i*width:(i+1)*width]) {
					t.Fatal("wrong stored bytes")
				}
			}
			frame := make([]uint64, 2*target.frameSize())
			frame[1], frame[2] = 21, memory[21]
			pc, _ := step(img.base, 0, frame, 400, target.access, []any{a})
			if target.ops[pc].k != "return" || frame[target.ops[pc].a] != memory[count-22] {
				t.Fatal("native operations fell back to services")
			}
			before := bytes.Clone(a.data)
			for _, i := range []int{-1, count, count + 1, math.MaxInt, math.MinInt} {
				rejects(t, func() { p.run("update", []val{v, intValue(i), {bits: 1}}) }, "index out of bounds")
				rejects(t, func() { p.run("read", []val{v, intValue(i)}) }, "index out of bounds")
			}
			if !bytes.Equal(before, a.data) {
				t.Fatal("fault changed array contents")
			}
			rejects(t, func() { p.run("read", []val{{ref: p.allocateArray(typ, 0, nil)}, intValue(0)}) }, "index out of bounds")
		})
	}
}

func TestNativeArrayRoots(t *testing.T) {
	isolate(t)
	const src = `
 function fill(a:Array<i32>,n:i64,q:Channel<i64>){
    let total=0;
    for(let i=0;i<200000;i++){
      a[4*i+n]=i32(i);
      total+=i64(a[4*i+n]);
    }
    send(q,total);
 }
 function main():i64{
   let a=array<i32>(800000);
   let q=channel<i64>(1);
   for(let j=0;j<4;j++){coro fill(a,j,q);}
   let sum=recv(q)+recv(q)+recv(q)+recv(q);
   let check=0;
   for(let i=0;i<length(a);i++){check+=i64(a[i]);}
   assert(check==sum);
   return sum;
 }`
	for _, tier := range []string{"1", "auto"} {
		t.Setenv("TYGO_TIER", tier)
		p := compileSource(t, src)
		stopped := make(chan struct{})
		done := make(chan int)
		go func() {
			count := 0
			for {
				runtime.GC()
				count++
				select {
				case <-stopped:
					done <- count
					return
				default:
				}
			}
		}()
		func() {
			defer func() { close(stopped); t.Logf("tier=%s collections=%d", tier, <-done) }()
			for range 3 {
				if got := p.execute("main"); got.bits != 4*200000*199999/2 {
					t.Fatal(got)
				}
			}
		}()
		p.close()
	}
}

func TestNativeArrayRebinding(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_TIER", "1")
	p := compileSource(t, `
 struct Box{n:i64;}
 function lengthOf<T>(xs:Array<T>):i64{return length(xs);}
 function main(){
   let a=array<i64>(3);
   let b=a;
   a[0]=1;
   let i=0;
   while(i<100){
     a=array<i64>(i+2);
     a[0]=i;
     a[length(a)-1]=i+1;
     assert(a[0]==i && a[i+1]==i+1 && length(a)==i+2);
     i++;
   }
   assert(b[0]==1 && a[0]==99);
   assert(lengthOf(a)==101);
   assert(lengthOf(array<string>(30))==30);
   assert(lengthOf(array<Box>(4))==4);
   assert(lengthOf(array<number>(8))==8);
 }`)
	p.execute("main")
}
