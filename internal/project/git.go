package project

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"tygo/third_party/semver"
)

type repository struct {
	dir     string
	commits map[string]string
	tags    []string
}
type revision struct{ hash, version string }

var commitID = regexp.MustCompile("^([0-9a-f]{40}|[0-9a-f]{64})$")

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.Output()
	if err != nil {
		detail := ""
		if fail, ok := err.(*exec.ExitError); ok {
			detail = strings.TrimSpace(string(fail.Stderr))
		}
		return "", fmt.Errorf("git %s: %w %s", args[0], err, detail)
	}
	return strings.TrimSpace(string(output)), nil
}
func (s *solver) repo(origin source) (*repository, error) {
	if repo := s.repositories[origin.git]; repo != nil {
		return repo, nil
	}
	root := s.Cache
	if root == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			root = filepath.Join(dir, "tygo")
		}
		if root == "" || os.MkdirAll(filepath.Join(root, "git"), 0700) != nil {
			root = s.temp
		}
	}
	base := filepath.Join(root, "git")
	if err := os.MkdirAll(base, 0700); err != nil {
		return nil, err
	}
	dir := filepath.Join(base, fmt.Sprintf("%x", sha256.Sum256([]byte(origin.git))))
	_, statErr := os.Stat(dir)
	if os.IsNotExist(statErr) {
		if s.Offline {
			return nil, fmt.Errorf("git source %s is unavailable offline", origin.id)
		}
		staging, err := os.MkdirTemp(base, "clone-*")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(staging)
		if _, err = git(s.root, "clone", "--quiet", "--mirror", "--no-local", "--", origin.git, staging); err != nil {
			return nil, err
		}
		if err = os.Rename(staging, dir); err != nil {
			if _, statErr = os.Stat(dir); statErr != nil {
				return nil, err
			}
		}
	} else if statErr != nil {
		return nil, statErr
	} else if s.Update && !s.Offline {
		if _, err := git(dir, "fetch", "--quiet", "--prune", "--force", "origin"); err != nil {
			return nil, err
		}
	}
	repo := &repository{dir: dir, commits: map[string]string{}}
	s.repositories[origin.git] = repo
	return repo, nil
}
func (r *repository) commit(ref string) (string, error) {
	if pinned := r.commits[ref]; pinned != "" {
		return pinned, nil
	}
	id, err := git(r.dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", err
	}
	if !commitID.MatchString(id) {
		return "", fmt.Errorf("invalid git object ID for %q", ref)
	}
	r.commits[ref] = id
	return id, nil
}
func (s *solver) verifyRevision(n *node, requests []request) error {
	if n.git == "" || !s.Update {
		return nil
	}
	hasRev := false
	for _, q := range requests {
		if q.spec.rev == "" {
			continue
		}
		hasRev = true
		repo, err := s.repo(q.src)
		if err != nil {
			return err
		}
		want, err := repo.commit(q.spec.rev)
		if err != nil {
			return err
		}
		if n.revision != want {
			return fmt.Errorf("%s requires %s at %s", q.parent, n.name, want)
		}
	}
	if !hasRev {
		options, err := s.candidates(requests)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(options, func(rev revision) bool {
			return n.revision == rev.hash && (rev.version == "" || n.version == rev.version)
		}) {
			return fmt.Errorf("revision of %s is outside requested releases", n.name)
		}
	}
	return nil
}
func (s *solver) candidates(requests []request) ([]revision, error) {
	name := requests[0].spec.name
	origin := requests[0].src
	if !s.Update {
		pin := s.previous[name]
		if !commitID.MatchString(pin.Revision) {
			return nil, fmt.Errorf("missing git revision in tygo.lock for %s", name)
		}
		return []revision{{pin.Revision, pin.Version}}, nil
	}
	r, err := s.repo(origin)
	if err != nil {
		return nil, err
	}
	ref := ""
	versioned := false
	for _, req := range requests {
		if req.spec.rev != "" {
			ref = req.spec.rev
		}
		versioned = versioned || req.spec.version != ""
	}
	if ref == "" && versioned {
		if r.tags == nil {
			tags, err := git(r.dir, "for-each-ref", "--format=%(refname:strip=2)", "refs/tags")
			if err != nil {
				return nil, err
			}
			r.tags = strings.Split(tags, "\n")
		}
		var candidates []revision
		anyVersion := false
		for _, tag := range r.tags {
			v := strings.TrimPrefix(tag, "v")
			if !validVersion(v) {
				continue
			}
			anyVersion = true
			if slices.ContainsFunc(requests, func(q request) bool { return len(q.spec.accepts) != 0 && !q.spec.accepts.matches(v) }) {
				continue
			}
			hash, err := r.commit("refs/tags/" + tag)
			if err != nil {
				return nil, err
			}
			candidates = append(candidates, revision{hash, v})
		}
		if anyVersion {
			slices.SortStableFunc(candidates, func(a, b revision) int { return semver.Compare("v"+b.version, "v"+a.version) })
			return candidates, nil
		}
	}
	if ref == "" {
		ref = "HEAD"
	}
	hash, err := r.commit(ref)
	if err != nil {
		return nil, err
	}
	return []revision{{hash, ""}}, nil
}

func (s *solver) checkout(src source, rev revision) (*node, error) {
	key := src.id + "#" + rev.hash
	if cached := s.loaded[key]; cached != nil {
		return cached, nil
	}
	repo, err := s.repo(src)
	if err != nil {
		return nil, err
	}
	if _, err = repo.commit(rev.hash); err != nil {
		if s.Offline || s.Update {
			return nil, fmt.Errorf("missing pinned revision %s: %w", rev.hash, err)
		}
		if _, err = git(repo.dir, "fetch", "--quiet", "origin", rev.hash); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp(s.temp, "checkout-*")
	if err != nil {
		return nil, err
	}
	if _, err = git(s.temp, "clone", "--quiet", "--shared", "--no-checkout", "--", repo.dir, dir); err != nil {
		return nil, err
	}
	if _, err = git(dir, "checkout", "--quiet", "--detach", rev.hash); err != nil {
		return nil, err
	}
	meta, err := readManifest(dir)
	if err != nil {
		return nil, err
	}
	src.path = dir
	src.checkout = dir
	src.origin = key
	pkg := &node{manifest: meta, source: src, revision: rev.hash}
	s.loaded[key] = pkg
	return pkg, nil
}
