//go:build !minimal && !tygo_no_time

package main

import (
	"fmt"
	"math"
	"time"
)

func init() {
	const module = "std/time"
	start := time.Now()
	provide(module, "monotonicNanos():i64", func(*task, []string, []val) val { return val{bits: uint64(time.Since(start))} })
	provide(module, "unixMillis():i64", func(*task, []string, []val) val { return val{bits: uint64(time.Now().UnixMilli())} })
	provide(module, "sleepMillis(ms:i64):Result<bool,string>", func(m *task, _ []string, a []val) val {
		if a[0].bits > uint64(math.MaxInt64/time.Millisecond) {
			return errorValue(fmt.Errorf("invalid duration"))
		}
		timer := time.NewTimer(time.Duration(a[0].bits) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-m.stop:
			panic(m.failure)
		case <-timer.C:
			return okValue(boolean(true))
		}
	})
}
