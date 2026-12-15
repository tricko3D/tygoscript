package project

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"tygo/internal/jsondata"
)

type Pin struct {
	Version      string   `json:"version"`
	Source       string   `json:"source"`
	Revision     string   `json:"revision,omitempty"`
	Requested    []string `json:"requested,omitempty"`
	Digest       string   `json:"digest"`
	Features     []string `json:"features,omitempty"`
	Dependencies []string `json:"dependencies,omitempty"`
}
type lockfile struct {
	Format   int            `json:"format"`
	Packages map[string]Pin `json:"packages"`
}
type File struct {
	Path string
	Text string
}
type Package struct {
	Name, Version          string
	Files                  []File
	Features, Dependencies []string
}
type Project struct {
	Members  []string
	Primary  string
	Packages map[string]Package
	Lock     []byte
}

func (s *solver) readPins() error {
	if s.Update {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(s.root, "tygo.lock"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var lock lockfile
	raw, err := jsondata.Parse(string(data))
	if err != nil || json.Unmarshal(data, &lock) != nil || lock.Format != 1 || lock.Packages == nil {
		return fmt.Errorf("invalid tygo.lock (run tygo lock)")
	}
	normalized, err := json.Marshal(lock)
	if err != nil {
		return err
	}
	shape, err := jsondata.Parse(string(normalized))
	if err != nil || !reflect.DeepEqual(raw, shape) {
		return fmt.Errorf("invalid tygo.lock schema (run tygo lock)")
	}
	s.previous = lock.Packages
	return nil
}
func (s *solver) materialize(g *graph) (*Project, error) {
	result := &Project{Primary: s.primary, Members: sorted(s.members), Packages: map[string]Package{}}
	resolved := lockfile{Format: 1, Packages: map[string]Pin{}}
	for _, name := range sorted(g.selected) {
		pkg := g.selected[name]
		use := g.selections[name]
		files, err := use.sources(pkg.path, true)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		data := Package{Name: name, Version: pkg.version, Features: sorted(use.enabled), Dependencies: sorted(use.dependencies)}
		digest := sha256.New()
		fmt.Fprintf(digest, "%d:", len(pkg.raw))
		digest.Write(pkg.raw)
		for _, file := range files {
			contents, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			rel, err := filepath.Rel(pkg.path, file)
			if err != nil {
				return nil, err
			}
			rel = filepath.ToSlash(rel)
			fmt.Fprintf(digest, "%d:%s:%d:", len(rel), rel, len(contents))
			digest.Write(contents)
			path := name + "/" + rel
			if s.members[name] != nil {
				path = s.localPath(file)
			}
			data.Files = append(data.Files, File{path, string(contents)})
		}
		result.Packages[name] = data
		if s.members[name] != nil {
			continue
		}
		pin := Pin{Version: pkg.version, Source: pkg.id, Revision: pkg.revision, Digest: fmt.Sprintf("%x", digest.Sum(nil)), Features: data.Features, Dependencies: data.Dependencies}
		for _, r := range g.requests[name] {
			if r.spec.rev != "" {
				pin.Requested = append(pin.Requested, r.parent+"="+r.spec.rev)
			}
		}
		slices.Sort(pin.Requested)
		if !s.Update && !reflect.DeepEqual(s.previous[name], pin) {
			return nil, fmt.Errorf("dependency changed or missing from tygo.lock: %s (run tygo lock)", name)
		}
		resolved.Packages[name] = pin
	}
	for name := range s.previous {
		if _, present := resolved.Packages[name]; !present {
			return nil, fmt.Errorf("stale tygo.lock entry for %s (run tygo lock)", name)
		}
	}
	data, err := json.MarshalIndent(resolved, "", "  ")
	if err != nil {
		return nil, err
	}
	result.Lock = append(data, '\n')
	return result, nil
}

func Resolve(dir string, options Options) (*Project, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	temp, err := os.MkdirTemp("", "tygo-project-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(temp)
	s := solver{Options: options, root: root, temp: temp, members: map[string]*node{}, loaded: map[string]*node{}, repositories: map[string]*repository{}}
	if err = s.workspace(); err != nil {
		return nil, err
	}
	if err = s.readPins(); err != nil {
		return nil, err
	}
	graph, err := s.solve(maps.Clone(s.members))
	if err != nil {
		return nil, err
	}
	return s.materialize(graph)
}

func Local(dir string, options Options) (*Project, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	s := solver{Options: options, root: root, members: map[string]*node{}, loaded: map[string]*node{}}
	if err = s.workspace(); err != nil {
		return nil, err
	}
	users, err := s.expand(s.members)
	if err != nil {
		return nil, err
	}
	return s.materialize(users)
}
