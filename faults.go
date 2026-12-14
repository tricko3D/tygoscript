package main

import (
	"fmt"
	"strings"
	"tygo/internal/syntax"
)

const maxCallDepth = 4096
const maxTraceFrames = 32

type task struct {
	*execution
	depth int
}

type callTrace struct {
	at       syntax.Pos
	name     string
	previous *callTrace
}

type runtimeFault struct {
	cause  any
	frames *callTrace
	count  int
}

func (f runtimeFault) Error() string {
	var trace []*callTrace
	for frame := f.frames; frame != nil; frame = frame.previous {
		trace = append(trace, frame)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s: %v", trace[len(trace)-1].at, f.cause)
	for i := len(trace) - 1; i >= 0; i-- {
		x := trace[i]
		fmt.Fprintf(&out, "\n  at %s (%s)", x.name, x.at)
	}
	if f.count > maxTraceFrames {
		fmt.Fprintf(&out, "\n  … %d more calls", f.count-maxTraceFrames)
	}
	return out.String()
}
func (t *task) leave(f *fn, pc *int) {
	t.depth--
	if failure := recover(); failure != nil {
		trace, ok := failure.(runtimeFault)
		if !ok {
			trace = runtimeFault{cause: failure}
		}
		trace.count++
		if trace.count <= maxTraceFrames {
			var at syntax.Pos
			if *pc >= 0 && *pc < len(f.locations) {
				at = f.locations[*pc]
			}
			trace.frames = &callTrace{at, f.name, trace.frames}
		}
		panic(trace)
	}
}
