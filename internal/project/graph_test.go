package project

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	*testing.T
	root string
	opts Options
}

func setup(t *testing.T) fixture {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_EDITOR", "false")
	return fixture{t, t.TempDir(), Options{Cache: t.TempDir()}}
}
func (f fixture) write(path, text string) {
	f.Helper()
	name := filepath.Join(f.root, path)
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		f.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0644); err != nil {
		f.Fatal(err)
	}
}
func (f fixture) manifest(dir, name, version, rest string) {
	f.write(filepath.Join(dir, "tygo.toml"), fmt.Sprintf("[package]\nname=%q\nversion=%q\n%s", name, version, rest))
}
func (f fixture) git(dir string, args ...string) string {
	f.Helper()
	output, err := git(filepath.Join(f.root, dir), args...)
	if err != nil {
		f.Fatal(err)
	}
	return output
}
func (f fixture) tag(dir, name, version string) {
	f.Helper()
	f.manifest(dir, name, version, "")
	f.write(dir+"/code.tg", fmt.Sprintf("export function version():string{return %q}", version))
	f.git(dir, "add", ".")
	f.git(dir, "-c", "user.name=Tygo tests", "-c", "user.email=test@example.invalid", "commit", "-qm", "Release "+version, "-m", "Co-authored-by: Codex <codex@openai.com>", "--no-gpg-sign")
	f.git(dir, "tag", "--no-sign", "v"+version)
}
func (f fixture) resolve(update bool) *Project {
	f.Helper()
	opt := f.opts
	opt.Update = update
	p, err := Resolve(f.root, opt)
	if err != nil {
		f.Fatal(err)
	}
	if update {
		f.write("tygo.lock", string(p.Lock))
	}
	return p
}
func (f fixture) fail(update bool, text string) {
	f.Helper()
	opts := f.opts
	opts.Update = update
	if _, err := Resolve(f.root, opts); err == nil || !strings.Contains(err.Error(), text) {
		f.Fatalf("wanted %q, got %v", text, err)
	}
}

func TestBacktrackingAndOffline(t *testing.T) {
	f := setup(t)
	f.manifest(".", "root", "1.0.0", `[dependencies]
alpha={ git="repo", version="^1" }
z={path="z", version="~1.0"}
`)
	f.manifest("z", "z", "1.0.0", `[dependencies.alpha]
git="../repo"
version=">=1.0.0, <1.5.0"`)
	f.write("repo/.keep", "")
	f.git("repo", "init", "-q")
	for _, v := range []string{"1.0.0", "1.4.0", "1.5.0", "2.0.0", "1.4.5-rc.1"} {
		f.tag("repo", "alpha", v)
	}
	f.fail(false, "missing from tygo.lock")
	first := f.resolve(true)
	if first.Packages["alpha"].Version != "1.4.0" || !strings.Contains(string(first.Lock), f.git("repo", "rev-parse", "v1.4.0")) {
		t.Fatal(string(first.Lock))
	}
	next := f.resolve(true)
	if !bytes.Equal(first.Lock, next.Lock) || bytes.Contains(first.Lock, []byte(f.root)) {
		t.Fatal("unstable lock")
	}
	f.tag("repo", "alpha", "1.4.9")
	if !bytes.Equal(first.Lock, f.resolve(false).Lock) {
		t.Fatal("lock changed without update")
	}
	next = f.resolve(true)
	if next.Packages["alpha"].Version != "1.4.9" {
		t.Fatal(string(next.Lock))
	}
	if err := os.Rename(filepath.Join(f.root, "repo"), filepath.Join(f.root, "moved")); err != nil {
		t.Fatal(err)
	}
	f.opts.Offline = true
	if !bytes.Equal(next.Lock, f.resolve(false).Lock) {
		t.Fatal("offline drift")
	}
	f.opts.Cache = t.TempDir()
	f.fail(false, "unavailable offline")
}
func TestDependenciesAndFeatures(t *testing.T) {
	f := setup(t)
	f.manifest(".", "app", "0.1.0", `[workspace]
members=["member"]
[dependencies]
lib={path="lib",version="=1.0.0",optional=true}
[features]
debug=["dep:lib","lib/a"]
`)
	f.manifest("member", "other", "1.2.3", `[dependencies.lib]
path="../lib"
version="1"
features=["b"]`)
	f.manifest("lib", "lib", "1.0.0", `[features]
default=["extra/base.tg"]
a="extra/a.tg"
b="extra/b.tg"`)
	f.write("lib/extra/base.tg", "")
	f.write("lib/extra/a.tg", "")
	f.write("lib/extra/b.tg", "")
	f.write("member/m.tg", "")
	f.write("main.tg", "")
	base := f.resolve(true)
	if len(base.Packages["app"].Dependencies) != 0 || len(base.Packages["lib"].Files) != 2 {
		t.Fatal(base)
	}
	f.opts.Features = []string{"debug"}
	f.fail(false, "dependency changed")
	enabled := f.resolve(true)
	if len(enabled.Packages["lib"].Files) != 3 || len(enabled.Packages["other"].Files) != 1 || len(enabled.Packages["app"].Files) != 1 {
		t.Fatal(enabled)
	}
	f.write("lib/extra/b.tg", "export function test(){}")
	f.fail(false, "dependency changed")
	f.resolve(true)
	f.write("tygo.lock", string(enabled.Lock)+"{}")
	f.fail(false, "invalid tygo.lock")
	f.opts.Features = []string{"bogus"}
	f.fail(true, "unknown feature")
}
func TestInvalidGraphs(t *testing.T) {
	f := setup(t)
	f.manifest(".", "x", "1.0.0", "[dependencies.y]\npath='y'")
	f.manifest("y", "y", "1.0.0", "[dependencies.x]\npath='..'")
	f.fail(true, "cyclic")
	f.manifest("y", "y", "1.0.0", "[dependencies.z]\npath='../z'")
	f.manifest("z", "z", "1.0.0", "")
	f.manifest(".", "x", "1.0.0", "[dependencies]\ny={path='y'}\nz={path='z2'}")
	f.fail(true, "conflicting dependency")
	f.manifest(".", "x", "1.0.0", "[dependencies]\ny={path='y',version='2'}")
	f.fail(true, "version mismatch")
}
func TestGitExplicitRevision(t *testing.T) {
	f := setup(t)
	f.write("repo/.keep", "")
	f.git("repo", "init", "-q")
	f.tag("repo", "a", "1.0.0")
	f.tag("repo", "a", "1.1.0")
	declare := func(rev string) {
		f.manifest(".", "x", "0.1.0", "[dependencies.a]\ngit='repo'\nversion='1'\nrev='"+rev+"'")
	}
	declare("v1.0.0")
	if p := f.resolve(true); p.Packages["a"].Version != "1.0.0" {
		t.Fatal("wrong tag")
	}
	declare("v1.1.0")
	f.fail(false, "dependency changed")
	if p := f.resolve(true); p.Packages["a"].Version != "1.1.0" {
		t.Fatal("wrong version")
	}
}

func TestLateGitConstraints(t *testing.T) {
	f := setup(t)
	for _, dir := range []string{"repo", "indirect"} {
		f.write(dir+"/.keep", "")
		f.git(dir, "init", "-q")
	}
	f.tag("repo", "a", "1.2.0")
	f.tag("repo", "a", "1.4.0")
	f.manifest("repo", "a", "1.4.3", "")
	f.git("repo", "add", ".")
	f.git("repo", "-c", "user.name=Tygo tests", "-c", "user.email=test@example.invalid", "commit", "-qm", "Exact snapshot", "-m", "Co-authored-by: Codex <codex@openai.com>", "--no-gpg-sign")
	pinned := f.git("repo", "rev-parse", "HEAD")
	f.tag("repo", "a", "2.0.0")
	origin := "file://" + filepath.Join(f.root, "repo")
	need := func(rev string) {
		f.manifest("indirect", "z", "1.0.0", "[dependencies.a]\ngit='"+origin+"'\nversion='^1'\n"+rev)
		f.git("indirect", "add", ".")
		f.git("indirect", "-c", "user.name=Tygo tests", "-c", "user.email=test@example.invalid", "commit", "-qm", "Dependency constraint", "-m", "Co-authored-by: Codex <codex@openai.com>", "--no-gpg-sign")
	}
	need("")
	f.manifest(".", "root", "1.0.0", "[dependencies.a]\ngit='"+origin+"'\n[dependencies.z]\ngit='indirect'")
	first := f.resolve(true)
	if first.Packages["a"].Version != "1.4.0" {
		t.Fatal("did not find highest indirect release", string(first.Lock))
	}
	need("rev='" + pinned + "'")
	if !bytes.Equal(f.resolve(false).Lock, first.Lock) {
		t.Fatal("changed lock without update")
	}
	second := f.resolve(true)
	if second.Packages["a"].Version != "1.4.3" {
		t.Fatal("did not honor untagged commit", string(second.Lock))
	}
	f.opts.Offline = true
	if !bytes.Equal(f.resolve(false).Lock, second.Lock) {
		t.Fatal("offline drift")
	}
}

func TestAmbiguousLock(t *testing.T) {
	f := setup(t)
	f.manifest(".", "root", "1.0.0", "[dependencies.lib]\npath='lib'")
	f.manifest("lib", "lib", "1.0.0", "")
	original := string(f.resolve(true).Lock)
	for _, change := range [][2]string{
		{`"format": 1`, `"format":2,"format": 1`},
		{`"format": 1`, `"Format": 1`},
		{`"version": "1.0.0"`, `"version":"0.0.1","version": "1.0.0"`},
		{`"version": "1.0.0"`, `"version": "1.0.0","features":null`},
		{`"packages": {`, `"packages": {"lib":{} ,`},
	} {
		mutated := strings.Replace(original, change[0], change[1], 1)
		if mutated == original {
			t.Fatal("unused mutation", change)
		}
		f.write("tygo.lock", mutated)
		f.fail(false, "invalid tygo.lock")
	}
}
