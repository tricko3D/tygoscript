package main

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestParkedCoroutineScale(t *testing.T) {
	isolate(t)
	const count = 8192
	type observation struct {
		active, parked, tasks, threads int
	}
	var record observation
	provide("std/test", "observe():void", func(m *task, _ []string, _ []val) val {
		deadline := time.Now().Add(20 * time.Second)
		for {
			m.poll()
			lock := m.lock()
			record.active, record.parked = m.active, m.parked
			lock.Unlock()
			if record.parked == count {
				break
			}
			if time.Now().After(deadline) {
				panic(fmt.Sprintf("only %d of %d children parked", record.parked, count))
			}
			runtime.Gosched()
		}
		runtime.GC()
		record.tasks = runtime.NumGoroutine()
		record.threads, _ = runtime.ThreadCreateProfile(nil)
		return val{}
	})
	t.Cleanup(func() { delete(library, qualify("std/test", "observe")) })
	const src = `
	import {observe} from "std/test";
	class Item{id:i64;}
	function waitForRelease(gate:Channel<bool>,n:i64,total:Atomic) {
		let item=Item(n);
		assert(!(receive(gate)??false));
		add(total,item.id);
	}
	function launch(count:i64,total:Atomic){
		let gate=channel<bool>(0);
		for(let i=0;i<count;i++){coro waitForRelease(gate,i,total);}
		observe();
		close(gate);
	}
	`
	for _, tier := range []string{"0", "1"} {
		t.Run(tier, func(t *testing.T) {
			t.Setenv("TYGO_TIER", tier)
			p := compileSource(t, src)
			before := runtime.NumGoroutine()
			threadsBefore, _ := runtime.ThreadCreateProfile(nil)
			total := new(atomic.Int64)
			p.run("launch", []val{intValue(count), {ref: total}})
			if got := total.Load(); got != count*(count-1)/2 {
				t.Fatal("lost child or managed root", got)
			}
			if record.active != count+1 || record.parked != count || record.tasks < count || record.threads <= 0 || record.threads >= count {
				t.Fatal("unobserved multiplexing", record)
			}
			t.Logf("workers=%d active=%d parked=%d runtimeTasksBefore=%d runtimeTasksParked=%d runtimeThreadRecordsBefore=%d runtimeThreadRecordsParked=%d sum=%d", cap(nativeWorkers), record.active, record.parked, before, record.tasks, threadsBefore, record.threads, total.Load())
		})
	}
}
