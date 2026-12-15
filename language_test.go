package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"tygo/internal/project"
)

func compileSource(t testing.TB, src string) *program {
	t.Helper()
	m := newProgram()
	t.Cleanup(m.close)
	m.parse(src)
	m.check()
	return m
}
func isolate(t testing.TB) { t.Setenv("TYGO_CACHE", t.TempDir()); t.Setenv("TYGO_TIER", "auto") }
func TestExamples(t *testing.T) {
	isolate(t)
	m := compileSource(t, string(must(os.ReadFile("examples/tests.tg"))))
	for n, d := range m.defs {
		if strings.HasPrefix(n, "test") && len(d.params) == 0 {
			for range 12 {
				m.execute(n)
			}
		}
	}
}
func rejects(t *testing.T, f func(), msg string) {
	t.Helper()
	defer func() {
		if e := recover(); e == nil || !strings.Contains(fmt.Sprint(e), msg) {
			t.Errorf("expected %q got %v", msg, e)
		}
	}()
	f()
}
func TestReject(t *testing.T) {
	for body, msg := range map[string]string{
		"let n:i8=128": "outside", "let a:bool=42": "expected bool", "let n=null": "unknown binding", "let n=undefined": "unknown binding", "let n=Some(1);match(n){Some(x)=>x}": "non-exhaustive", "let q=channel<string>(0);send(q,2)": "expected string", "let x=Some(1)?": "propagation", "let a=1;let a=2": "duplicate", "if (1) {}": "expected bool", "let x:Missing=42": "unknown type", "let a:u8=1;let b:i64=2;a=a+b": "expected u8", "let a:i64?=None;a=2": "expected Option"} {
		t.Run(body, func(t *testing.T) { rejects(t, func() { compileSource(t, "function main(){"+body+"}") }, msg) })
	}
}
func TestDifferential(t *testing.T) {
	isolate(t)
	rng := rand.New(rand.NewPCG(123, 456))
	for _, typ := range []string{"i8", "u8", "i16", "u16", "i32", "u32", "i64", "u64"} {
		m := compileSource(t, fmt.Sprintf("function f(x:%s,y:%s):%s{return (x+y)*y-x}", typ, typ, typ))
		for range 1000 {
			x, y := rng.Uint64(), rng.Uint64()
			expected := (x+y)*y - x
			switch typ {
			case "i8":
				expected = uint64(int8(expected))
			case "i16":
				expected = uint64(int16(expected))
			case "i32":
				expected = uint64(int32(expected))
			case "u8":
				expected = uint64(uint8(expected))
			case "u16":
				expected = uint64(uint16(expected))
			case "u32":
				expected = uint64(uint32(expected))
			}
			if got := m.run("f", []val{{bits: x}, {bits: y}}).bits; got != expected {
				t.Fatalf("%s got %x want %x", typ, got, expected)
			}
		}
	}
}
func TestCache(t *testing.T) {
	isolate(t)
	run := func(x int) string {
		m := newProgram()
		defer m.close()
		m.parse(fmt.Sprintf("function main():i64{return %d}", x))
		m.check()
		if m.execute("main").bits != uint64(x) {
			t.Fatal(x)
		}
		return m.images.path
	}
	k := run(3)
	if k != run(3) || k == run(4) {
		t.Fatal("cache key")
	}
	path := k
	b := must(os.ReadFile(path))
	b[len(b)-1] ^= 1
	must(0, os.WriteFile(path, b, 0600))
	run(3)
	if readBundle(path) == nil {
		t.Fatal("corrupt cache not repaired")
	}
}
func TestPackages(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	t.Chdir(dir)
	must(0, os.Mkdir("lib", 0755))
	write := func(p, s string) { must(0, os.WriteFile(filepath.Join(dir, p), []byte(s), 0644)) }
	write("lib/tygo.toml", "[package]\nname=\"dep\"\nversion=\"1.0.0\"")
	write("lib/f.tg", "export function value():i64{return 123}")
	t.Setenv("TYGO_HOME", t.TempDir())
	t.Setenv("TYGO_FEATURES", "")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git := func(dir string, args ...string) {
		c := exec.Command("git", args...)
		c.Dir = dir
		if data, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, data)
		}
	}
	git("lib", "init", "-q")
	git("lib", "add", ".")
	commit := func() {
		git("lib", "-c", "user.name=Tygo", "-c", "user.email=test@example.invalid", "commit", "--no-gpg-sign", "-qam", "fixture", "-m", "Co-authored-by: Codex <codex@openai.com>")
	}
	commit()
	for _, mode := range []string{"git", "path"} {
		write("tygo.toml", "[package]\nname=\"app\"\nversion=\"1.0.0\"\n[dependencies.dep]\nversion=\"1.0.0\"\n"+mode+"=\"lib\"")
		cli([]string{"lock"})
		if mode == "git" {
			write("lib/f.tg", "export function value():i64{return 456}")
			commit()
		}
		m := newProgram()
		defer m.close()
		m.include(must(project.Resolve(".", defaultOptions())), "app")
		m.parse("import {value} from \"dep\";function main():i64{return value()}")
		m.check()
		want := uint64(123)
		if mode == "path" {
			want = 456
		}
		if m.execute("main").bits != want {
			t.Fatal("resolution")
		}
	}
	write("lib/f.tg", "")
	rejects(t, func() { cli([]string{"check"}) }, "dependency changed")
}
func TestConcurrentGC(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 class Cell { n:i64; }
 function work(c:Cell,l:Mutex,q:Channel<Cell>){lock(l);c.n=c.n+1;unlock(l);send(q,c)}
 function main():i64{let c=Cell(0);let q=channel<Cell>(1);let l=mutex();let i=0;while(i<1000){coro work(c,l,q);i=i+1}while(i>0){recv(q);i=i-1}return c.n}`)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				runtime.GC()
				time.Sleep(time.Millisecond)
			}
		}
	}()
	if m.execute("main").bits != 1000 {
		t.Fatal("lost update")
	}
}
func BenchmarkTier(b *testing.B) {
	for tier := range 2 {
		b.Run(fmt.Sprint(tier), func(b *testing.B) {
			isolate(b)
			m := compileSource(b, string(must(os.ReadFile("examples/bench.tg"))))
			f := m.funcs["kernel"]
			f.machine.policy = policy(1 + tier)
			f.compile(false)
			b.ResetTimer()
			for range b.N {

				if m.run("kernel", []val{{bits: 10000000}}).bits != 49999995000000 {
					b.Fatal("bad sum")
				}
			}
		})
	}
}
func TestAdaptive(t *testing.T) {
	isolate(t)
	m := compileSource(t, `
 function f(a:number,b:number):number{let n=a+b;return n-1}
 function loop(n:i64):number{let s:number=0;let i=0;while(i<n){s=s+3;i=i+1}return s}`)
	for range 20 {
		for _, v := range []struct{ a, b, w any }{{int64(10), int64(5), int64(14)}, {int64(1), float64(2.5), float64(2.5)}, {int64(9223372036854775807), int64(1), float64(9223372036854775808)}, {int64(-9223372036854775808), int64(0), float64(-9223372036854775808)}} {
			if x := m.run("f", []val{{ref: v.a}, {ref: v.b}}).ref; x != v.w {
				t.Fatalf("%v got %T %v", v, x, x)
			}
		}
		if x := m.run("loop", []val{{bits: 50}}).ref; x != int64(150) {
			t.Fatal(x)
		}
	}
}
func TestCoroutineSyntax(t *testing.T) {
	rejects(t, func() { compileSource(t, "function work(){} function main(){go work();}") }, "unknown binding go")
	rejects(t, func() { compileSource(t, "function value():i64{return 1} function main(){coro value();}") }, "coro expects void function")
}
func TestLocalStruct(t *testing.T) {
	m := compileSource(t, `struct Vec{x:i64;y:i64}
 function main():i64{let x=2;let v=Vec(x,4);x=3;v.y=v.x+v.y;return v.y}`)
	for _, o := range m.funcs["main"].ops {
		if o.k == "record" {
			t.Fatal("allocation survived")
		}
	}
	for range 20 {
		if m.execute("main").bits != 6 {
			t.Fatal("alias")
		}
	}
}
func TestLayout(t *testing.T) {
	m := compileSource(t, "struct Sample { a:u8; b:i16; c:f64; }")
	l := m.layout("Sample")
	if l.stride != 16 || l.columns[1].offset != 2 || l.columns[2].offset != 8 {
		t.Fatal(l)
	}
	rejects(t, func() { compileSource(t, "class A{private n:i64;} function main(){let a=A(1);print(a.n)}") }, "private")
}
func TestFeatureWorkspace(t *testing.T) {
	t.Chdir(t.TempDir())
	must(0, os.Mkdir("part", 0755))
	must(0, os.WriteFile("part/a.tg", nil, 0644))
	must(0, os.WriteFile("tygo.toml", []byte("[package]\nname=\"test\"\nversion=\"1.0.0\"\n[features]\nextra=\"extra/code.tg\"\n[workspace]\nmembers=[\"part\"]"), 0644))
	t.Setenv("TYGO_FEATURES", "extra")
	must(0, os.Mkdir("extra", 0755))
	must(0, os.WriteFile("extra/code.tg", nil, 0644))
	files := must(project.Resolve(".", defaultOptions())).Packages["test"].Files
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path)
	}
	if strings.Join(paths, ",") != "extra/code.tg,part/a.tg" {
		t.Fatal(paths)
	}
}
func TestFormat(t *testing.T) {
	src := "function main() {  \nprint(\"}\");\n}\n"
	out := format(src)
	if out != "function main() {\n  print(\"}\");\n}\n" || format(out) != out {
		t.Fatal(out)
	}
}
