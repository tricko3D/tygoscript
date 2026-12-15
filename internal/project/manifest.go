package project

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type dependency struct {
	name, path, git, rev, version string
	accepts                       requirement
	optional, noDefaults          bool
	features                      []string
}
type manifest struct {
	name, version    string
	sources, members []string
	deps             map[string]dependency
	features         map[string][]string
	raw              []byte
}

var packageName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9_-]*$")

func sorted[V any](m map[string]V) []string { return slices.Sorted(maps.Keys(m)) }
func get[T any](t table, key string, err *error) T {
	var zero T
	value, ok := t[key]
	if !ok {
		return zero
	}
	delete(t, key)
	v, valid := value.(T)
	if !valid && *err == nil {
		*err = fmt.Errorf("%s expects %T", key, zero)
	}
	return v
}
func parseManifest(path string, raw []byte) (*manifest, error) {
	doc, err := readTOML(path, raw)
	if err != nil {
		return nil, err
	}
	m := &manifest{raw: raw, deps: map[string]dependency{}, features: map[string][]string{}}
	for _, section := range sorted(doc) {
		t := doc[section]
		switch section {
		case "package":
			m.name = get[string](t, "name", &err)
			m.version = get[string](t, "version", &err)
			m.sources = get[[]string](t, "sources", &err)
			if !packageName.MatchString(m.name) || !validVersion(m.version) {
				return nil, fmt.Errorf("%s: invalid package name or version", path)
			}
		case "workspace":
			m.members = get[[]string](t, "members", &err)
		case "features":
			for _, name := range sorted(t) {
				if !packageName.MatchString(name) {
					return nil, fmt.Errorf("%s: invalid feature name %q", path, name)
				}
				switch data := t[name].(type) {
				case []string:
					m.features[name] = data
				case string:
					m.features[name] = []string{data}
				default:
					return nil, fmt.Errorf("%s: feature %s needs a string or string array", path, name)
				}
				delete(t, name)
			}
		case "dependencies":
		default:
			name, found := strings.CutPrefix(section, "dependencies.")
			if !found || !packageName.MatchString(name) {
				return nil, fmt.Errorf("%s: unknown manifest section %s", path, section)
			}
			d := dependency{name: name}
			for _, key := range []string{"path", "git", "rev", "version"} {
				if raw, ok := t[key].(string); ok && (strings.TrimSpace(raw) == "" || strings.ContainsRune(raw, 0)) {
					return nil, fmt.Errorf("%s [%s]: invalid %s", path, section, key)
				}
			}
			d.path = get[string](t, "path", &err)
			d.git = get[string](t, "git", &err)
			d.rev = get[string](t, "rev", &err)
			d.version = get[string](t, "version", &err)
			d.optional = get[bool](t, "optional", &err)
			d.features = get[[]string](t, "features", &err)
			if _, specified := t["default-features"]; specified {
				d.noDefaults = !get[bool](t, "default-features", &err)
			}
			if err == nil {
				if (d.path == "") == (d.git == "") || d.path != "" && d.rev != "" {
					return nil, fmt.Errorf("%s: %s requires exactly one path or git source, rev requires git", path, name)
				}
				if d.version != "" {
					d.accepts, err = parseRequirement(d.version)
				}
				m.deps[name] = d
			}
		}
		if err != nil {
			return nil, fmt.Errorf("%s [%s]: %w", path, section, err)
		}
		if len(t) != 0 {
			return nil, fmt.Errorf("%s [%s]: unexpected key %s", path, section, sorted(t)[0])
		}
	}
	if m.name == "" && (len(m.members) == 0 || len(m.features) != 0 || len(m.deps) != 0) {
		return nil, fmt.Errorf("%s: missing package name or version", path)
	}
	if len(m.sources) == 0 {
		m.sources = []string{"*.tg"}
	}
	return m, nil
}
func readManifest(dir string) (*manifest, error) {
	path := filepath.Join(dir, "tygo.toml")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return parseManifest(path, raw)
}

type featureSet map[string]bool
type selection struct {
	files        []string
	enabled      featureSet
	dependencies map[string]dependency
}

func (m *manifest) selectFeatures(set featureSet) (selection, error) {
	s := selection{files: slices.Clone(m.sources), enabled: featureSet{}, dependencies: map[string]dependency{}}
	for key, d := range m.deps {
		if !d.optional {
			s.dependencies[key] = d
		}
	}
	pending := sorted(set)
	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]
		if s.enabled[name] {
			continue
		}
		values, ok := m.features[name]
		if !ok {
			return s, fmt.Errorf("%s: unknown feature %s", m.name, name)
		}
		s.enabled[name] = true
		for _, value := range values {
			if strings.HasSuffix(value, ".tg") {
				s.files = append(s.files, value)
				continue
			}
			member, feature, qualified := strings.Cut(value, "/")
			if qualified || strings.HasPrefix(value, "dep:") {
				k := strings.TrimPrefix(member, "dep:")
				d, found := m.deps[k]
				if !found || qualified && feature == "" {
					return s, fmt.Errorf("%s: invalid dependency feature %s", m.name, value)
				}
				if current, exists := s.dependencies[k]; exists {
					d = current
				}
				if feature != "" && !slices.Contains(d.features, feature) {
					d.features = append(slices.Clone(d.features), feature)
				}
				s.dependencies[k] = d
				continue
			}
			pending = append(pending, value)
		}
	}
	return s, nil
}

func (s selection) sources(dir string, require bool) ([]string, error) {
	var files []string
	seen := map[string]bool{}
	for _, pattern := range s.files {
		if !filepath.IsLocal(pattern) || !strings.HasSuffix(pattern, ".tg") {
			return nil, fmt.Errorf("source must be a relative .tg path: %q", pattern)
		}
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return nil, err
		}
		if len(matches) == 0 && pattern != "*.tg" {
			if require {
				return nil, fmt.Errorf("no files for %s", pattern)
			}
			matches = []string{filepath.Join(dir, pattern)}
		}
		for _, path := range matches {
			if seen[path] {
				continue
			}
			seen[path] = true
			files = append(files, path)
		}
	}
	slices.Sort(files)
	return files, nil
}
