package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSharedScheduling(t *testing.T) {
	isolate(t)
	p := compileSource(t, `
 function read(q:Channel<i64>):i64{return recv(q);}
 function write(q:Channel<i64>):void{send(q,42);}
 function fail(){assert(false);}
 function finish(){}
 `)
	domain := new(sharedScheduler)
	run := func(e *execution, key string, q *channel) chan any {
		r := make(chan any, 1)
		go func() {
			var args []val
			if q != nil {
				args = []val{{ref: q}}
			}
			v := e.invokeRoot(key, args)
			<-e.finished
			if e.failure != nil {
				r <- e.failure
			} else {
				r <- v
			}
		}()
		return r
	}
	get := func(r chan any) any {
		select {
		case result := <-r:
			return result
		case <-time.After(5 * time.Second):
			t.Fatal("unjoined invocation")
		}
		return nil
	}
	for range 200 {
		q := newChannel(0)
		left, right, third := p.begin(domain), p.begin(domain), p.begin(domain)
		a, b, c := run(left, "read", q), run(right, "write", q), run(third, "fail", nil)
		if got, ok := get(a).(val); !ok || got.bits != 42 {
			t.Fatal(got)
		}
		if _, ok := get(b).(val); !ok {
			t.Fatal("sender failed")
		}
		if !strings.Contains(fmt.Sprint(get(c)), "assertion failed") {
			t.Fatal("isolated failure lost")
		}
		if left.parked != 0 || right.parked != 0 {
			t.Fatal("parked count not released")
		}
		one, two := p.begin(domain), p.begin(domain)
		a, b = run(one, "read", q), run(two, "finish", nil)
		get(b)
		if !strings.Contains(fmt.Sprint(get(a)), "deadlock") {
			t.Fatal("missed last active exit")
		}
	}
	domain.mu.Lock()
	defer domain.mu.Unlock()
	if len(domain.roots) != 0 {
		t.Fatal("retained execution")
	}
}
func TestSharedCancellation(t *testing.T) {
	p := newProgram()
	domain := new(sharedScheduler)
	a, b := p.begin(domain), p.begin(domain)
	q := newChannel(0)
	_, wait := a.register([]transfer{{ch: q}, {ch: q}}, false)
	mu := a.lock()
	a.cancel("stopped")
	mu.Unlock()
	if wait.registrations != nil || q.receivers.Len() != 0 || a.parked != 0 {
		t.Fatal("stale registration after cancellation")
	}
	if result := b.communicate([]transfer{{ch: q, send: true}}, true); result.index != -1 {
		t.Fatal("delivered after cancellation")
	}
}
