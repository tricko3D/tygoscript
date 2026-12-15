package project

import (
	"reflect"
	"strings"
	"testing"
)

func TestManifest(t *testing.T) {
	src := `
[package]
name = "game"
version = '2.0.0-rc.3+build'
sources = [ 'main.tg', # source files
      "lib/*.tg", ]
[dependencies]
common = { path = 'lib#2', version = "^2.0", features=["test"], default-features = false }
[dependencies."widgets"]
git = 'file:///path/to/repo'
rev = "v1.2.3"
optional = true
[features]
default = ["debug"]
debug = ["debug/code.tg","dep:widgets","widgets/fast"]
other = "other.tg"
[workspace]
members = ["demo"]
`
	for _, text := range []string{src, strings.ReplaceAll(src, "\n", "\r\n")} {
		m, err := parseManifest("sample", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		s, err := m.selectFeatures(featureSet{"default": true})
		if err != nil {
			t.Fatal(err)
		}
		if m.name != "game" || !s.dependencies["common"].noDefaults || s.dependencies["common"].path != "lib#2" || !reflect.DeepEqual(s.dependencies["widgets"].features, []string{"fast"}) || !reflect.DeepEqual(s.files, []string{"main.tg", "lib/*.tg", "debug/code.tg"}) {
			t.Fatal(m, s)
		}
		s, err = m.selectFeatures(featureSet{})
		if err != nil || len(s.dependencies) != 1 {
			t.Fatal(err, s)
		}
	}
}
func TestMalformedManifest(t *testing.T) {
	header := "[package]\nname='app'\nversion='1.0.0'\n"
	for _, extra := range []string{
		"[dependencies.x]\npath='a'\nversion=''", "[dependencies.x]\ngit='repo'\nrev='  '",
		"[dependencies.x]\npath=''\ngit='url'",
		"name='dup'", "version='01.0.0'", "[package]", "[dependencies]\nx={path='y',path='z'}", "[workspace]\nmembers=[1,2]", "[workspace]\nmembers=['a' 'b']",
		"[dependencies.foo]\npath='a'\ngit='b'", "[dependencies]\nx={path='a',}", "[features]\nmode=true", "[dependencies.x]\npath=true",
		"[features]\na='\\'\n[b]", "[dependencies]\nx={path='y'}\nx.rev='test'", "sources=[\"\\x20\"]", "badkey='v'", "[wrong]", "[workspace]\nmembers=[] # bad\x00",
	} {
		if _, err := parseManifest("bad", []byte(header+extra)); err == nil {
			t.Errorf("accepted %q", extra)
		}
	}
}
func FuzzManifest(f *testing.F) {
	f.Add([]byte("[package]\nname='game'\nversion='1.0.0'\n[dependencies]\na={path='a'}"))
	f.Fuzz(func(t *testing.T, src []byte) {
		if len(src) < 16384 {
			parseManifest("sample", src)
		}
	})
}
