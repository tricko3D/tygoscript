package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"os"
	"testing"
)

func TestNativeRowLayout(t *testing.T) {
	isolate(t)
	t.Setenv("TYGO_PACKED_ROWS", "on")
	const src = `
	struct Cell {
		tag:i8; count:u16; value:f32; flag:bool; delta:i32; price:f64; wide:u64;
		advance(by:i32) {
			this.tag-=1;
			this.count+=257;
			this.value=-this.value;
			this.flag=!this.flag;
			this.delta+=by;
			this.price+=0.25;
			this.wide+=3;
		}
	}
	function update(a:Array<Cell>,i:i64,n:i32):f64 {
		let cell=a[i];
		cell.advance(n);
		a[i]=cell;
		return cell.price;
	}
	function mutate(a:Array<Cell>,i:i64,n:i32){a[i].advance(n);}
	function clearAt(a:Array<Cell>,i:i64){a[i]=Cell(0,0,0.0,false,0,0.0,0);}
	function read(a:Array<Cell>,i:i64):i64{return i64(a[i].tag);}
	`
	for _, tier := range []string{"0", "1"} {
		t.Run(tier, func(t *testing.T) {
			t.Setenv("TYGO_TIER", tier)
			p := compileSource(t, src)
			const count = 43
			const stride = 32
			a := p.allocateArray("Cell", count, nil)
			if a.format.stride != stride {
				t.Fatal(a.format)
			}
			for _, name := range []string{"update", "mutate"} {
				f := p.funcs[name]
				if countOperation(f, "readRow") != 1 || countOperation(f, "writeRow") != 1 || countOperation(f, "method") != 0 || f.access == nil || f.access.width != stride || !f.access.write {
					t.Fatal(f.formatIR())
				}
			}
			want := bytes.Repeat([]byte{0xab}, count*stride)
			order := binary.LittleEndian
			for i := range count {
				row := want[i*stride:]
				row[0] = byte(i + 110)
				order.PutUint16(row[2:], uint16(i+65500))
				order.PutUint32(row[4:], math.Float32bits(float32(i)*0.125))
				row[8] = byte(i % 2)
				order.PutUint32(row[12:], uint32(i))
				order.PutUint64(row[16:], math.Float64bits(0.5*float64(i)))
				order.PutUint64(row[24:], math.MaxUint64-uint64(i))
			}
			copy(a.data, want)
			rng := rand.New(rand.NewPCG(879, 732))
			for j := range 1600 {
				i := rng.IntN(count)
				delta := int32(rng.Uint32())
				row := want[i*stride:]
				row[0]--
				order.PutUint16(row[2:], order.Uint16(row[2:])+257)
				row[7] ^= 128
				row[8] ^= 1
				order.PutUint32(row[12:], order.Uint32(row[12:])+uint32(delta))
				price := math.Float64frombits(order.Uint64(row[16:])) + 0.25
				order.PutUint64(row[16:], math.Float64bits(price))
				order.PutUint64(row[24:], order.Uint64(row[24:])+3)
				args := []val{{ref: a}, intValue(i), intValue(int(delta))}
				if j%2 == 0 {
					if got := p.run("update", args); got.bits != math.Float64bits(price) {
						t.Fatal("price", j, got)
					}
				} else {
					p.run("mutate", args)
				}
				if got := p.run("read", args[:2]); got.bits != uint64(int8(row[0])) {
					t.Fatal("sign", j, got)
				}
				if !bytes.Equal(a.data, want) {
					t.Fatalf("step %d row %d got %x want %x", j, i, a.data[i*stride:(i+1)*stride], row[:stride])
				}
			}
			for _, i := range []int{-1, count, math.MaxInt, math.MinInt} {
				for _, name := range []string{"read", "clearAt"} {
					rejects(t, func() { p.run(name, []val{{ref: a}, intValue(i)}) }, "array index out of bounds")
				}
			}
			if !bytes.Equal(a.data, want) {
				t.Fatal("fault corrupted storage")
			}
			if tier == "1" {
				f := p.funcs["update"]
				img := f.compile(false)
				frame := make([]uint64, f.frameSize()*2)
				frame[1], frame[2] = 1, 42
				pc, ticks := step(img.base, 0, frame, 500, f.access, []any{a})
				if f.ops[pc].k != "return" || ticks != 500 {
					t.Fatal("row access reached runtime", pc)
				}
			}
		})
	}
}

func TestRowFallbacks(t *testing.T) {
	isolate(t)
	const src = `
	struct Item{score:i32;code:i16;}
	struct Managed{score:i32;label:string;}
	function original(x:Item):i32{return x.score;}
	function change(a:Array<Item>, b:Array<Item>,i:i64) {
		let local=a[i];
		local.score+=7;
		b[0]=local;
		assert(original(a[i])==1);
		a[i].code=12;
		assert(original(a[i])==1 && a[i].code==12);
		assert(b[0].score==8 && b[0].code==2);
	}
	function main(){
		let a=array<Item>(3,Item(1,2));
		change(a,a,1);
		let b=array<Item>(1);
		change(a,b,2);
		let names=array<Managed>(1,Managed(5,"ok"));
		names[0].score=6;
		assert(names[0].score==6 && names[0].label=="ok");
	}
	`
	for _, rows := range []string{"on", "off"} {
		t.Setenv("TYGO_PACKED_ROWS", rows)
		p := compileSource(t, src)
		f := p.funcs["change"]
		if countOperation(f, "at") == 0 || (countOperation(f, "readRow") > 0) != (rows == "on") {
			t.Fatal(f.formatIR())
		}
		for range 12 {
			p.execute("main")
		}
	}
}

func TestRowSharing(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
	struct Pair{x:i64;y:i64;}
	function work(items:Array<Pair>, id:i64){
		for(let i=0;i<8000;i++){
			let next=i*8+id;
			items[0]=Pair(next,-next);
			let p=items[0];
			assert(p.x+p.y==0);
		}
	}
	function main(){
		let a=array<Pair>(1);
		for(let i=0;i<8;i++){coro work(a,i);}
		gc();
	}`)
	for _, tier := range []policy{baseline, optimized} {
		for _, f := range p.funcs {
			f.machine.policy = tier
		}
		p.execute("main")
	}
}

func TestSimulation(t *testing.T) {
	isolate(t)
	src := string(must(os.ReadFile("examples/simulation/main.tg")))
	for _, rows := range []string{"off", "on"} {
		t.Setenv("TYGO_PACKED_ROWS", rows)
		p := compileSource(t, src)
		for _, tier := range []policy{baseline, optimized} {
			for _, f := range p.funcs {
				f.machine.policy = tier
			}
			for _, n := range []int{0, 1, 7, 64} {
				var want int64
				for i := int64(100); i < int64(100+n); i++ {
					x, y, dx, dy := i%97, 3*i%113, i%5-2, i%11-5
					for range 65 {
						x += dx
						dy--
						y += dy
						if y < 0 {
							y = -y
							dy = -dy
						}
					}
					want += (i + 1) * (x + 3*y + 5*dx + 7*dy)
				}
				got := p.run("simulate", []val{intValue(100), intValue(n), intValue(65)})
				if int64(got.bits) != want {
					t.Fatal(rows, tier, n, got, want)
				}
			}
		}
	}
}
