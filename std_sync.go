//go:build !minimal && !tygo_no_sync

package main

import (
	"runtime"
	"sync/atomic"
)

type latch struct {
	remaining atomic.Int64
	ready     *channel
}

func init() {
	const module = "std/sync"
	libraryTypes["Latch"] = 0
	provide(module, "latch(n:i64):Latch", func(m *task, _ []string, a []val) val {
		n := int64(a[0].bits)
		if n < 0 {
			panic("negative latch count")
		}
		gate := &latch{ready: newChannel(0)}
		gate.remaining.Store(n)
		if n == 0 {
			m.closeChannel(gate.ready)
		}
		return val{ref: gate}
	})
	provide(module, "done(gate:Latch):void", func(m *task, _ []string, a []val) val {
		gate := a[0].ref.(*latch)
		n := gate.remaining.Add(-1)
		if n < 0 {
			panic("latch is already open")
		}
		if n == 0 {
			m.closeChannel(gate.ready)
		}
		return val{}
	})
	provide(module, "wait(gate:Latch):void", func(m *task, _ []string, a []val) val {
		m.communicate([]transfer{{ch: a[0].ref.(*latch).ready}}, false)
		return val{}
	})
	provide(module, "tryLock(l:Mutex):bool", func(m *task, _ []string, a []val) val {
		return boolean(m.communicate([]transfer{{ch: a[0].ref.(*channel), send: true}}, true).index == 0)
	})
	provide(module, "yield():void", func(*task, []string, []val) val { runtime.Gosched(); return val{} })
	provide(module, "workers():i64", func(*task, []string, []val) val { return intValue(cap(nativeWorkers)) })
}
