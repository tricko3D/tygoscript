package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type manifest map[string]map[string]string

func readManifest(dir string) manifest {
	data := must(os.ReadFile(filepath.Join(dir, "tygo.toml")))
	m := manifest{}
	var section map[string]string
	for _, line := range strings.Split(string(data), "\n") {
		s := strings.TrimSpace(line)
		if s == "" || strings.HasPrefix(s, "#") {
			continue
		}
		if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
			key := s[1 : len(s)-1]
			if m[key] != nil {
				panic("duplicate table")
			}
			section = map[string]string{}
			m[key] = section
			continue
		}
		k, v, ok := strings.Cut(s, "=")
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if !ok || section == nil {
			panic("invalid manifest line " + s)
		}
		if _, ok := section[k]; ok {
			panic("duplicate manifest key " + k)
		}
		if strings.HasPrefix(v, "[") {
			section[k] = v
		} else {
			section[k] = must(strconv.Unquote(v))
		}
	}
	return m
}

type pin struct{ Version, Revision, Digest string }
type resolver struct {
	old, next map[string]pin
	visiting  map[string]bool
	m         *program
	update    bool
}

var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func git(dir string, args ...string) string {
	c := exec.Command("git", args...)
	c.Dir = dir
	return strings.TrimSpace(string(must(c.Output())))
}
func (r *resolver) load(dir, name string, d map[string]string) {
	if r.visiting[name] {
		panic("cyclic dependency " + name)
	}
	r.visiting[name] = true
	defer delete(r.visiting, name)
	prev := r.old[name]
	rev := ""
	if url := d["git"]; url != "" {
		if !strings.Contains(url, ":") && !filepath.IsAbs(url) {
			url = filepath.Join(dir, url)
		}
		temp := must(os.MkdirTemp("", "tygo-git"))
		defer os.RemoveAll(temp)
		git(dir, "clone", "--quiet", "--no-checkout", "--", url, temp)
		dir = temp
		ref := d["rev"]
		if prev.Revision != "" && !r.update {
			ref = prev.Revision
		}
		if ref == "" {
			ref = "HEAD"
		}
		rev = git(dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		git(dir, "checkout", "--quiet", "--detach", rev)
	} else {
		if d["path"] == "" {
			panic("missing dependency path or git")
		}
		dir = filepath.Join(dir, d["path"])
	}
	mf := readManifest(dir)
	pkg := mf["package"]
	v := pkg["version"]
	if pkg["name"] != name || !versionPattern.MatchString(v) || d["version"] != v {
		panic("dependency identity/version mismatch " + name)
	}
	hash := sha256.New()
	hash.Write(must(os.ReadFile(filepath.Join(dir, "tygo.toml"))))
	var sources []string
	for _, path := range must(filepath.Glob(filepath.Join(dir, "*.tg"))) {
		s := must(os.ReadFile(path))
		fmt.Fprintf(hash, "%q:%d:", filepath.Base(path), len(s))
		hash.Write(s)
		sources = append(sources, string(s))
	}
	current := pin{v, rev, fmt.Sprintf("%x", hash.Sum(nil))}
	if !r.update && prev != current {
		panic("dependency changed or missing from tygo.lock: " + name + " (run tygo lock)")
	}
	if existing, ok := r.next[name]; ok {
		if existing != current {
			panic("conflicting dependency " + name)
		}
		return
	}
	r.next[name] = current
	r.deps(dir, mf)
	r.m.module = name
	for _, s := range sources {
		r.m.parse(s)
	}
	r.m.module = ""
}
func (r *resolver) deps(dir string, mf manifest) {
	mod := mf["package"]["name"]
	if dir == "." {
		mod = ""
	}
	r.m.dependencies[mod] = map[string]bool{}
	var keys []string
	for k := range mf {
		if strings.HasPrefix(k, "dependencies.") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		name := strings.TrimPrefix(k, "dependencies.")
		r.m.dependencies[mod][name] = true
		r.load(dir, name, mf[k])
	}
}
func (m *program) resolve(update bool) []string {
	mf := readManifest(".")
	pkg := mf["package"]
	if pkg["name"] == "" || !versionPattern.MatchString(pkg["version"]) {
		panic("invalid package name or version")
	}
	r := resolver{map[string]pin{}, map[string]pin{}, map[string]bool{}, m, update}
	if b, e := os.ReadFile("tygo.lock"); e == nil && !update {
		if e = json.Unmarshal(b, &r.old); e != nil {
			panic(e)
		}
	}
	r.deps(".", mf)
	if update {
		if e := os.WriteFile("tygo.lock", append(must(json.MarshalIndent(r.next, "", "  ")), '\n'), 0644); e != nil {
			panic(e)
		}
	}
	files := must(filepath.Glob("*.tg"))
	for _, f := range strings.Split(os.Getenv("TYGO_FEATURES"), ",") {
		if f != "" {
			p := mf["features"][f]
			if p == "" {
				panic("unknown feature " + f)
			}
			files = append(files, p)
		}
	}
	if raw := mf["workspace"]["members"]; raw != "" {
		var dirs []string
		if e := json.Unmarshal([]byte(raw), &dirs); e != nil {
			panic(e)
		}
		for _, dir := range dirs {
			files = append(files, must(filepath.Glob(filepath.Join(dir, "*.tg")))...)
		}
	}
	return files
}
