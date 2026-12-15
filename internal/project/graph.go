package project

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Options struct {
	Update, Offline, NoDefaults bool
	Cache                       string
	Features                    []string
	Package                     string
}

type source struct {
	id, path, git    string
	checkout, origin string
}
type node struct {
	*manifest
	source
	revision string
}
type request struct {
	parent string
	spec   dependency
	src    source
}
type graph struct {
	selected   map[string]*node
	selections map[string]selection
	requests   map[string][]request
}
type solver struct {
	Options
	root, temp   string
	members      map[string]*node
	primary      string
	previous     map[string]Pin
	repositories map[string]*repository
	loaded       map[string]*node
	late         map[string][]request
}

func (s *solver) localPath(path string) string {
	name, err := filepath.Rel(s.root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}
	return filepath.ToSlash(name)
}
func (s *solver) resolveSource(parent *node, dep dependency) (source, error) {
	ref := dep.path
	if dep.git != "" {
		ref = dep.git
		if strings.Contains(ref, ":") {
			return source{id: "git+" + ref, git: ref}, nil
		}
	}
	if !filepath.IsAbs(ref) {
		ref = filepath.Join(parent.path, ref)
	}
	ref = filepath.Clean(ref)
	if parent.checkout != "" {
		rel, err := filepath.Rel(parent.checkout, ref)
		if err != nil || !filepath.IsLocal(rel) || dep.git != "" {
			return source{}, fmt.Errorf("dependency %s must be inside its git checkout or use a git URL", dep.name)
		}
		return source{id: parent.origin + "//" + filepath.ToSlash(rel), path: ref, checkout: parent.checkout, origin: parent.origin}, nil
	}
	if dep.git != "" {
		return source{id: "git+" + s.localPath(ref), git: ref}, nil
	}
	return source{id: "path+" + s.localPath(ref), path: ref}, nil
}
func (s *solver) loadPath(src source) (*node, error) {
	if cached := s.loaded[src.id]; cached != nil {
		return cached, nil
	}
	meta, err := readManifest(src.path)
	if err != nil {
		return nil, err
	}
	if meta.name == "" {
		return nil, fmt.Errorf("%s is a virtual workspace", src.path)
	}
	pkg := &node{manifest: meta, source: src}
	s.loaded[src.id] = pkg
	return pkg, nil
}
func (s *solver) workspace() error {
	root, err := readManifest(s.root)
	if err != nil {
		return err
	}
	if root.name != "" {
		n := &node{manifest: root, source: source{id: "path+.", path: s.root}}
		s.members[n.name] = n
		s.loaded[n.id] = n
		s.primary = root.name
	}
	for _, member := range root.members {
		if !filepath.IsLocal(member) || filepath.Clean(member) == "." {
			return fmt.Errorf("invalid workspace path %s", member)
		}
		dir := filepath.Join(s.root, member)
		if _, err := os.Stat(filepath.Join(dir, "tygo.toml")); os.IsNotExist(err) && root.name != "" {
			info, e := os.Stat(dir)
			if e != nil || !info.IsDir() {
				return fmt.Errorf("unknown workspace member %s", member)
			}
			root.sources = append(root.sources, filepath.Join(member, "*.tg"))
			continue
		}
		pkg, err := s.loadPath(source{id: "path+" + s.localPath(dir), path: dir})
		if err != nil {
			return err
		}
		if s.members[pkg.name] != nil {
			return fmt.Errorf("duplicate workspace package %s", pkg.name)
		}
		s.members[pkg.name] = pkg
	}
	if s.Package != "" && s.members[s.Package] == nil {
		return fmt.Errorf("unknown workspace package %s", s.Package)
	}
	if s.primary == "" && len(s.members) == 1 {
		s.primary = sorted(s.members)[0]
	}
	return nil
}
func enable(set featureSet, features []string, defaults bool, m *manifest) bool {
	n := len(set)
	for _, f := range features {
		set[f] = true
	}
	if _, exists := m.features["default"]; defaults && exists {
		set["default"] = true
	}
	return len(set) != n
}
func (s *solver) expand(selected map[string]*node) (*graph, error) {
	features := map[string]featureSet{}
	for name, p := range selected {
		features[name] = featureSet{}
		if s.members[name] != nil {
			enable(features[name], nil, !s.NoDefaults, p.manifest)
		}
	}
	for _, feature := range s.Features {
		if feature == "" {
			continue
		}
		pkg, f, ok := strings.Cut(feature, "/")
		if !ok {
			f = feature
			pkg = s.Package
			if pkg == "" {
				pkg = s.primary
			}
		}
		if s.members[pkg] == nil {
			return nil, fmt.Errorf("select a workspace member for feature %q", feature)
		}
		features[pkg][f] = true
	}
	g := &graph{selected: selected, selections: map[string]selection{}}
	names := sorted(selected)
	for changed := true; changed; {
		changed = false
		g.requests = map[string][]request{}
		for _, name := range names {
			p := selected[name]
			use, err := p.selectFeatures(features[name])
			if err != nil {
				return nil, err
			}
			g.selections[name] = use
			for _, k := range sorted(use.dependencies) {
				d := use.dependencies[k]
				src, err := s.resolveSource(p, d)
				if err != nil {
					return nil, err
				}
				q := request{name, d, src}
				g.requests[k] = append(g.requests[k], q)
				if target := selected[k]; target != nil {
					s.observe(q)
					if !q.matches(target) {
						return nil, fmt.Errorf("%s requires %s %s from %s, selected %s from %s", name, k, d.version, src.id, target.version, target.id)
					}
					if enable(features[k], d.features, !d.noDefaults, target.manifest) {
						changed = true
					}
				}
			}
		}
	}
	return g, nil
}
func (q request) matches(n *node) bool {
	return n.name == q.spec.name && n.id == q.src.id && (len(q.spec.accepts) == 0 || q.spec.accepts.matches(n.version))
}
func (g *graph) acyclic() error {
	visited := map[string]bool{}
	active := map[string]bool{}
	var walk func(string) error
	walk = func(k string) error {
		if active[k] {
			return fmt.Errorf("cyclic dependency %s", k)
		}
		if visited[k] {
			return nil
		}
		active[k] = true
		for _, d := range sorted(g.selections[k].dependencies) {
			if err := walk(d); err != nil {
				return err
			}
		}
		delete(active, k)
		visited[k] = true
		return nil
	}
	for _, name := range sorted(g.selected) {
		if err := walk(name); err != nil {
			return err
		}
	}
	return nil
}
func (s *solver) observe(q request) {
	if !s.Update || q.src.git == "" || q.spec.rev == "" && q.spec.version == "" {
		return
	}
	if s.late == nil {
		s.late = map[string][]request{}
	}
	for _, prior := range s.late[q.src.id] {
		if q.spec.name == prior.spec.name && q.spec.rev == prior.spec.rev && q.spec.version == prior.spec.version {
			return
		}
	}
	s.late[q.src.id] = append(s.late[q.src.id], q)
}

func (s *solver) alternatives(requests []request, offset int, choices []revision) ([]revision, int) {
	src := requests[0].src.id
	hints := s.late[src]
	for _, q := range hints[offset:] {
		if q.spec.name != requests[0].spec.name {
			continue
		}
		options, err := s.candidates(append(slices.Clone(requests), q))
		if err != nil {
			continue
		}
		for _, c := range options {
			if !slices.Contains(choices, c) {
				choices = append(choices, c)
			}
		}
	}
	return choices, len(hints)
}

func (g *graph) resolutionOrder() []string {
	names := sorted(g.requests)
	rank := func(name string) int {
		if g.selected[name] != nil {
			return 0
		}
		if g.requests[name][0].src.git == "" {
			return 1
		}
		for _, q := range g.requests[name] {
			if q.spec.rev != "" {
				return 2
			}
		}
		return 3
	}
	slices.SortStableFunc(names, func(a, b string) int { return rank(a) - rank(b) })
	return names
}

func (s *solver) solve(selected map[string]*node) (*graph, error) {
	g, err := s.expand(selected)
	if err != nil {
		return nil, err
	}
	if err = g.acyclic(); err != nil {
		return nil, err
	}
	var unavailable error
	for _, name := range g.resolutionOrder() {
		requests := g.requests[name]
		if selected[name] != nil {
			continue
		}
		origin := requests[0].src
		for _, q := range requests[1:] {
			if origin.id != q.src.id {
				return nil, fmt.Errorf("conflicting dependency sources for %s: %s and %s", name, origin.id, q.src.id)
			}
		}
		if !s.Update && s.previous[name].Source != origin.id {
			return nil, fmt.Errorf("dependency changed or missing from tygo.lock: %s (run tygo lock)", name)
		}
		revisions := []revision{{}}
		if origin.git != "" {
			revisions, err = s.candidates(requests)
			if err != nil {
				return nil, err
			}
		}
		var failure error
		hints := 0
		for i := 0; ; i++ {
			if i == len(revisions) {
				revisions, hints = s.alternatives(requests, hints, revisions)
				if i == len(revisions) {
					break
				}
			}
			rev := revisions[i]
			var n *node
			if origin.git != "" {
				n, err = s.checkout(origin, rev)
			} else {
				n, err = s.loadPath(origin)
			}
			if err != nil {
				failure = err
				continue
			}
			if rev.version != "" && n.version != rev.version {
				failure = fmt.Errorf("tag %s disagrees with manifest version %s", rev.version, n.version)
				continue
			}
			if slices.ContainsFunc(requests, func(q request) bool { return !q.matches(n) }) {
				failure = fmt.Errorf("identity/version mismatch %s %s", n.name, n.version)
				continue
			}
			next := maps.Clone(selected)
			next[name] = n
			result, err := s.solve(next)
			if err == nil {
				return result, nil
			}
			failure = err
		}
		if failure == nil {
			unavailable = fmt.Errorf("cannot resolve %s: no version satisfies all constraints", name)
			continue
		}
		return nil, fmt.Errorf("cannot resolve %s: %w", name, failure)
	}
	if unavailable != nil {
		return nil, unavailable
	}
	for _, name := range sorted(g.requests) {
		if err := s.verifyRevision(selected[name], g.requests[name]); err != nil {
			return nil, err
		}
	}
	return g, nil
}
