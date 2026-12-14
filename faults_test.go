package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestRuntimeDiagnostics(t *testing.T) {
	isolate(t)
	p := newProgram()
	defer p.close()
	p.parseFile("trace.tg", `function broken(x:i64):i64 {
  return 7/x;
}
function nested():i64 { return broken(0); }
function main(){ print(nested()); }
function worker(){ nested(); }
function spawn(){ coro worker(); }
function ok():i64{return 123;}
function recurse():i64{ return 1+recurse(); }
`)
	p.check()
	for _, test := range []struct {
		name  string
		parts []string
	}{
		{"main", []string{"trace.tg:2:", "division by zero", "at broken", "at nested", "at main"}},
		{"spawn", []string{"trace.tg:2:", "division by zero", "at broken", "at nested", "at worker"}},
		{"recurse", []string{"call depth exceeded", "more calls"}},
	} {
		func() {
			defer func() {
				message := fmt.Sprint(recover())
				for _, part := range test.parts {
					if !strings.Contains(message, part) {
						t.Fatalf("expected %q in %s", part, message)
					}
				}
				if len(message) > 4096 {
					t.Fatalf("unbounded stack length %d", len(message))
				}
			}()
			p.execute(test.name)
		}()
		if p.execute("ok").bits != 123 {
			t.Fatal("failed to restore runtime after fault")
		}
	}
}
