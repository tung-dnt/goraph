package arch

import (
	"strings"
	"testing"
)

func TestParsePatternRejects(t *testing.T) {
	for src, want := range map[string]string{
		"":                             `"" is not a path segment`,
		"internal//x":                  `"" is not a path segment`,
		"internal/":                    `"" is not a path segment`,
		"/internal":                    `"" is not a path segment`,
		"internal/../x":                `".." is not a path segment`,
		"internal/./x":                 `"." is not a path segment`,
		"internal/foo*":                "must be whole segments",
		"internal/{domain}x":           "must be whole segments",
		"internal/{name}":              "must be whole segments",
		"internal/{domain}/x/{domain}": "more than once",
	} {
		if _, err := ParsePattern(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParsePattern(%q) = %v, want an error containing %q", src, err, want)
		}
	}
}

func TestPatternMatch(t *testing.T) {
	declared := func(name string) bool { return name == "auth" || name == "note" }
	cases := []struct {
		pattern, path string
		domain        string
		ok            bool
	}{
		// literals
		{"cmd/web", "cmd/web", "", true},
		{"cmd/web", "cmd/admin", "", false},
		{"cmd/web", "cmd/web/x", "", false},
		{"cmd/web", "cmd", "", false},
		// * is one segment, never zero and never two
		{"cmd/*", "cmd/web", "", true},
		{"cmd/*", "cmd", "", false},
		{"cmd/*", "cmd/web/x", "", false},
		// ** is zero or more segments
		{"pkg/**", "pkg", "", true},
		{"pkg/**", "pkg/form", "", true},
		{"pkg/**", "pkg/form/deep/er", "", true},
		{"pkg/**", "pkgx", "", false},
		{"pkg/**", "internal/pkg", "", false},
		{"**", ".", "", true},
		{"**", "a/b", "", true},
		{"internal/**/db", "internal/db", "", true},
		{"internal/**/db", "internal/x/y/db", "", true},
		{"internal/**/db", "internal/x/y/dbx", "", false},
		// {domain} binds one segment, and only a declared name
		{"internal/{domain}", "internal/auth", "auth", true},
		{"internal/{domain}", "internal/server", "", false},
		{"internal/{domain}", "internal/auth/domain", "", false},
		{"internal/{domain}/domain", "internal/note/domain", "note", true},
		{"internal/{domain}/domain", "internal/note/adapters", "", false},
		{"internal/{domain}/delivery/**", "internal/note/delivery", "note", true},
		{"internal/{domain}/delivery/**", "internal/note/delivery/http/v1", "note", true},
		{"internal/{domain}/delivery/**", "internal/other/delivery", "", false},
		{"**/{domain}", "internal/auth", "auth", true},
		// the root package
		{".", ".", "", true},
		{".", "cmd", "", false},
		{"cmd", ".", "", false},
	}
	for _, c := range cases {
		p, err := ParsePattern(c.pattern)
		if err != nil {
			t.Fatalf("ParsePattern(%q): %v", c.pattern, err)
		}
		domain, ok := p.match(segments(c.path), declared)
		if ok != c.ok || domain != c.domain {
			t.Errorf("%q matches %q = (%q, %v), want (%q, %v)", c.pattern, c.path, domain, ok, c.domain, c.ok)
		}
	}
}
