package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func projectFixture(t *testing.T) func(string, string) {
	t.Helper()
	isolate(t)
	t.Setenv("TYGO_FEATURES", "")
	t.Chdir(t.TempDir())
	return func(path, s string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0644); err != nil {
			t.Fatal(err)
		}
	}
}
func TestWorkspaceCLI(t *testing.T) {
	write := projectFixture(t)
	write("tygo.toml", "[workspace]\nmembers=['a','b']")
	write("a/tygo.toml", "[package]\nname='app'\nversion='0.1.0'\n[dependencies.lib]\npath='../b'\nversion='1'\n[features]\nextra='extras/more.tg'")
	write("a/main.tg", `import {value} from "lib";
 function main(){assert(value()==42);}
 function testShared(){main();}`)
	write("a/extras/more.tg", `import {value} from "lib";function testExtra(){main();assert(value()==42);}`)
	write("b/tygo.toml", "[package]\nname='lib'\nversion='1.0.0'\n[dependencies.base]\npath='../c'")
	write("b/value.tg", `import {n} from "base";export function value():i64{return n()+1;} function testShared(){assert(n()==41);}`)
	write("c/tygo.toml", "[package]\nname='base'\nversion='1.0.0'")
	write("c/n.tg", "export function n():i64{return 41;}")
	cli([]string{"lock"})
	lock := must(os.ReadFile("tygo.lock"))
	cli([]string{"test", "--workspace", "--locked", "--count", "2"})
	cli([]string{"test", "--package", "app", "--features", "extra", "--filter", "Extra"})
	cli([]string{"check", "--offline", "--features", "app/extra"})
	cli([]string{"run", "--package", "app"})
	rejects(t, func() { cli([]string{"run"}) }, "select a workspace member")
	rejects(t, func() { cli([]string{"test", "--package", "lib", "--filter", "Extra"}) }, "no matching functions")
	write("a/illegal.tg", "import {n} from \"base\";")
	rejects(t, func() { cli([]string{"check"}) }, "missing export")
	write("c/n.tg", "export function n():i64{return 99;}")
	rejects(t, func() { cli([]string{"lock"}) }, "missing export")
	if !bytes.Equal(lock, must(os.ReadFile("tygo.lock"))) {
		t.Fatal("failed validation published a lock")
	}
}
func TestCLIExitStatus(t *testing.T) {
	write := projectFixture(t)
	write("a.tg", "function testBad():bool{return false;}")
	rejects(t, func() { cli([]string{"test"}) }, "returned false")
	write("a.tg", "function main():Result<bool,string>{return Err(\"failed\");}")
	rejects(t, func() { cli([]string{"run"}) }, "Err")
	rejects(t, func() { cli([]string{"run", "--workspace"}) }, "tygo.toml")
	rejects(t, func() { cli([]string{"bench", "--count", "0"}) }, "positive")
	rejects(t, func() { cli([]string{"fmt", "--check"}) }, "unformatted")
	cli([]string{"fmt"})
	cli([]string{"fmt", "--check"})
}
func TestTemporaryResolution(t *testing.T) {
	write := projectFixture(t)
	write("tygo.toml", "[package]\nname='app'\nversion='1.0.0'\n[dependencies.a]\npath='a'")
	write("main.tg", `import {value} from "a"; function main(){assert(value()==42);}`)
	write("a/tygo.toml", "[package]\nname='a'\nversion='1.0.0'")
	write("a/lib.tg", "export function value():i64{return 42;}")
	rejects(t, func() { cli([]string{"run", "--locked"}) }, "missing from tygo.lock")
	cli([]string{"run", "--locked=false"})
	if _, err := os.Stat("tygo.lock"); !os.IsNotExist(err) {
		t.Fatal("unlocked run published a lock")
	}
}
