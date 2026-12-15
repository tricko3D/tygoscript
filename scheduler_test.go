package main

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestFaultPropagation(t *testing.T) {
	isolate(t)
	const helpers = `
 function fail(){assert(false)}
 function wait(q:Channel<i64>){recv(q)}
 function spin(){let i=0;while(true){i=i+1}}
 function lockForever(l:Mutex){lock(l)}
 `
	cases := []struct{ name, body, reason string }{
		{"peer waiting", "let q=channel<i64>(0);coro wait(q);assert(false)", "assertion failed in main"},
		{"caller waiting", "let q=channel<i64>(0);coro fail();recv(q)", "assertion failed in fail"},
		{"lock waiting", "let l=mutex();lock(l);coro lockForever(l);assert(false)", "assertion failed in main"},
		{"native backedge", "coro spin();assert(false)", "assertion failed in main"},
		{"empty", "let q=channel<i64>(0);recv(q)", "deadlock"},
		{"abandoned sender", "let q=channel<i64>(0);send(q,3)", "deadlock"},
		{"detached wait", "let q=channel<i64>(1);coro wait(q)", "deadlock"},
		{"unlock", "let l=mutex();unlock(l)", "unlock of unlocked mutex"},
		{"recursive lock", "let l=mutex();lock(l);lock(l)", "deadlock"},
		{"double close", "let q=channel<i64>(0);close(q);close(q)", "close of closed channel"},
		{"closed sender", "let q=channel<i64>(1);close(q);send(q,2)", "send on closed channel"},
		{"closed receiver", "let q=channel<i64>(0);close(q);recv(q)", "receive on closed channel"},
		{"buffer size", "let q=channel<i64>(-1)", "negative channel capacity"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			m := compileSource(t, helpers+"function main(){"+test.body+"} function ok():i64{return 123}")
			for range 10 {
				result := make(chan any, 1)
				go func() { defer func() { result <- recover() }(); m.execute("main") }()
				select {
				case err := <-result:
					if !strings.Contains(fmt.Sprint(err), test.reason) {
						t.Fatalf("expected %q got %v", test.reason, err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("failed to terminate")
				}
				if m.execute("ok").bits != 123 {
					t.Fatal("fault leaked between executions")
				}
			}
		})
	}
}

func TestChannelModel(t *testing.T) {
	rng := rand.New(rand.NewPCG(50, 91))
	for capacity := range 10 {
		e := execution{active: 1}
		reference := make(chan uint64, capacity)
		q := newChannel(uint64(capacity))
		for i := range 10000 {
			x := uint64(i)
			if rng.IntN(2) == 1 {
				sent := false
				select {
				case reference <- x:
					sent = true
				default:
				}
				d := e.communicate([]transfer{{ch: q, send: true, value: val{bits: x}}}, true)
				if sent != (d.index == 0) {
					t.Fatal("send disagrees with reference")
				}
			} else {
				var expected uint64
				read := false
				select {
				case expected = <-reference:
					read = true
				default:
				}
				d := e.communicate([]transfer{{ch: q}}, true)
				if read != (d.index == 0) || expected != d.value.bits {
					t.Fatal("buffer order disagrees with reference")
				}
			}
		}
		close(reference)
		e.closeChannel(q)
		for expected := range reference {
			if d := e.communicate([]transfer{{ch: q}}, false); d.closed || d.value.bits != expected {
				t.Fatal("failed to drain")
			}
		}
		if !e.communicate([]transfer{{ch: q}}, false).closed {
			t.Fatal("expected closed channel")
		}
	}
}

func TestMultiRegistration(t *testing.T) {
	for range 500 {
		e := execution{active: 2}
		a, b := newChannel(0), newChannel(0)
		_, w := e.register([]transfer{{ch: a}, {ch: b}, {ch: a}}, false)
		e.communicate([]transfer{{ch: b, send: true, value: val{bits: 42}}}, false)
		if d := <-w.ready; d.index != 1 || d.value.bits != 42 || e.parked != 0 || a.receivers.Len() != 0 || b.receivers.Len() != 0 {
			t.Fatal("inconsistent selection", d)
		}
		if d := e.communicate([]transfer{{ch: a, send: true}}, true); d.index >= 0 {
			t.Fatal("stale registration")
		}
	}
}

func TestCoroutineStress(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 struct Pair {tag:i64; count:i64;}
 function produce(out:Channel<Pair>, id:i64){
  let i=0
  while(i<100){
   let p=Pair(id,i)
   send(out,p)
   p.count=-1
   i=i+1
  }
 }
 function main():i64{
  let a=channel<Pair>(0)
  let b=channel<Pair>(7)
  let c=channel<Pair>(1)
  let j=0
  while(j<20){
   coro produce(a,j)
   coro produce(b,j)
   coro produce(c,j)
   j=j+1
  }
  let i=0
  let total=0
  while(i<6000){
   let p=select(a,b,c)
   total=total+p.count+p.tag
   i=i+1
  }
  return total
 }`)
	for range 3 {
		if x := m.execute("main").bits; x != 354000 {
			t.Fatal("lost communication", x)
		}
		runtime.GC()
	}
}

func TestChannelPrimitives(t *testing.T) {
	m := compileSource(t, `
 function main(){
  let q=channel<i64>(1)
  assert((tryRecv(q)??77)==77)
  assert(trySend(q,3))
  assert(!trySend(q,4))
  close(q)
  assert((receive(q)??0)==3)
  assert((receive(q)??9)==9)
  let a=atomic()
  store(a,3)
  assert(compareExchange(a,3,7))
  assert(!compareExchange(a,3,8))
  assert(swap(a,9)==7)
  assert(load(a)==9)
 }`)
	for range 15 {
		m.execute("main")
	}
}

func TestWaitingSelection(t *testing.T) {
	var count [2]int
	for range 500 {
		e := execution{active: 2}
		q := newChannel(0)
		_, w := e.register([]transfer{{ch: q}, {ch: q}}, false)
		e.communicate([]transfer{{ch: q, send: true}}, false)
		count[(<-w.ready).index]++
		if e.parked != 0 || q.receivers.Len() != 0 {
			t.Fatal("stale registration")
		}
	}
	if count[0] == 0 || count[1] == 0 {
		t.Fatal("duplicate arms always resolved in source order", count)
	}
}
func TestCancellationWithdrawsAllArms(t *testing.T) {
	e := execution{active: 1, stop: make(chan struct{})}
	a, b := newChannel(0), newChannel(0)
	rejects(t, func() { e.communicate([]transfer{{ch: a}, {ch: b, send: true}, {ch: a}}, false) }, "deadlock")
	if e.parked != 0 || a.receivers.Len() != 0 || b.senders.Len() != 0 {
		t.Fatal("canceled wait retained registrations")
	}
}
