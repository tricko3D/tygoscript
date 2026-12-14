package project

import "testing"

func TestVersion(t *testing.T) {
	for _, bad := range []string{"", "1", "1.2", "01.0.0", "1.-1.0", "1.0.0-", "v1.0.0", "1.2.3-00", "1.0.0+build/"} {
		if validVersion(bad) {
			t.Errorf("valid %q", bad)
		}
	}
	for _, raw := range []string{"", "1.2.3.*", "**", "~*", "^v1.2.3", "< 1.2.3 beta", "1.2.3,", "1..2"} {
		if _, err := parseRequirement(raw); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, test := range []struct{ rangeText, yes, no string }{
		{"*", "1.2.3", "1.2.3-beta"},
		{"1.2.3", "1.9.9", "2.0.0"},
		{"^0.2.3", "0.2.8+local", "0.3.0"},
		{"^0.0.3", "0.0.3", "0.0.4"},
		{"0.0", "0.0.42", "0.1.0"},
		{"0", "0.36.12", "1.0.0"},
		{"~1.1", "1.1.8", "1.2.0"},
		{"1.2.*", "1.2.3", "1.3.0"},
		{"=1.2.3", "1.2.3+build.4", "1.2.4"},
		{">= 1.0.0, < 2.0.0", "1.99.0", "2.0.0"},
		{"> 1.2, <= 2.0", "2.0.21", "1.2.123"},
		{"1.2.3-beta.1", "1.2.3-beta.10", "1.3.0-beta.2"},
		{"999999999999999999999.0.0", "999999999999999999999.4.0", "999999999999999999998.9.0"},
	} {
		r, e := parseRequirement(test.rangeText)
		if e != nil || !r.matches(test.yes) || r.matches(test.no) {
			t.Errorf("%v got %v %v err %v", test, r.matches(test.yes), r.matches(test.no), e)
		}
	}
}
