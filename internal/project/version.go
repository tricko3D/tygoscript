package project

import (
	"fmt"
	"strings"
	"tygo/third_party/semver"
)

type comparator struct {
	op, version string
	precision   int
}
type requirement []comparator

func validVersion(s string) bool {
	base, _, _ := strings.Cut(s, "+")
	base, _, _ = strings.Cut(base, "-")
	return strings.Count(base, ".") == 2 && semver.IsValid("v"+s)
}
func parseRequirement(s string) (requirement, error) {
	var result requirement
	for _, part := range strings.Split(s, ",") {
		text := strings.TrimSpace(part)
		op := "^"
		for _, token := range []string{"<=", ">=", "=", "<", ">", "^", "~"} {
			if strings.HasPrefix(text, token) {
				op = token
				text = strings.TrimSpace(text[len(token):])
				break
			}
		}
		if text == "*" && strings.TrimSpace(part) == text {
			result = append(result, comparator{op: "*"})
			continue
		}
		if strings.HasSuffix(text, ".*") && strings.TrimSpace(part) == text {
			op = "="
			text = strings.TrimSuffix(text, ".*")
			if strings.Count(text, ".") >= 2 {
				return nil, fmt.Errorf("invalid wildcard %q", part)
			}
		}
		if !semver.IsValid("v" + text) {
			return nil, fmt.Errorf("invalid version requirement %q", part)
		}
		core, _, _ := strings.Cut(text, "-")
		core, _, _ = strings.Cut(core, "+")
		v := semver.Canonical("v" + text)
		result = append(result, comparator{op, v, 1 + strings.Count(core, ".")})
	}
	return result, nil
}
func versionCore(v string) string {
	return strings.TrimSuffix(semver.Canonical(v), semver.Prerelease(v))
}
func (r requirement) matches(value string) bool {
	if !validVersion(value) {
		return false
	}
	v := "v" + value
	stable := semver.Prerelease(v) == ""
	for _, c := range r {
		if !c.accepts(v) {
			return false
		}
		if semver.Prerelease(c.version) != "" && versionCore(c.version) == versionCore(v) {
			stable = true
		}
	}
	return stable
}
func (c comparator) accepts(v string) bool {
	n := semver.Compare(v, c.version)
	sameMajor := semver.Major(v) == semver.Major(c.version)
	sameMinor := semver.MajorMinor(v) == semver.MajorMinor(c.version)
	samePrefix := c.precision == 1 && sameMajor || c.precision == 2 && sameMinor
	switch c.op {
	case "*":
		return true
	case "=":
		return samePrefix || n == 0
	case "<":
		return n < 0 && !samePrefix
	case ">":
		return n > 0 && !samePrefix
	case "<=":
		return samePrefix || n <= 0
	case ">=":
		return n >= 0
	case "~":
		return n >= 0 && (sameMinor || c.precision == 1 && sameMajor)
	case "^":
		if n < 0 || !sameMajor {
			return false
		}
		if c.precision == 1 || semver.Major(c.version) != "v0" {
			return true
		}
		if c.precision == 2 || semver.MajorMinor(c.version) != "v0.0" {
			return sameMinor
		}
		return versionCore(v) == versionCore(c.version)
	}
	return false
}
