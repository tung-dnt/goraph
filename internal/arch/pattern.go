package arch

import (
	"fmt"
	"strings"
)

type segKind uint8

const (
	segLiteral segKind = iota
	segOne             // *
	segDomain          // {domain}
	segDeep            // **
)

type seg struct {
	kind segKind
	lit  string
}

// Pattern is a module-relative path pattern of slash-separated segments: a literal, * (one segment), {domain}
// (one segment that names a declared domain, which the match binds) or ** (zero or more segments, so pkg/**
// matches pkg itself). "." is the module's root package.
type Pattern struct {
	src  string
	segs []seg
}

// ParsePattern compiles src. It rejects empty segments, "." and ".." inside a path, a * or a brace that is not a
// whole segment, and a second {domain}.
func ParsePattern(src string) (Pattern, error) {
	if src == "." {
		return Pattern{src: src}, nil
	}
	parts := strings.Split(src, "/")
	segs := make([]seg, len(parts))
	domains := 0
	for i, s := range parts {
		switch {
		case s == "" || s == "." || s == "..":
			return Pattern{}, fmt.Errorf("pattern %q: %q is not a path segment", src, s)
		case s == "*":
			segs[i] = seg{kind: segOne}
		case s == "**":
			segs[i] = seg{kind: segDeep}
		case s == "{domain}":
			segs[i] = seg{kind: segDomain}
			domains++
		case strings.ContainsAny(s, "*{}"):
			return Pattern{}, fmt.Errorf("pattern %q: *, ** and {domain} must be whole segments, not part of %q", src, s)
		default:
			segs[i] = seg{kind: segLiteral, lit: s}
		}
	}
	if domains > 1 {
		return Pattern{}, fmt.Errorf("pattern %q binds {domain} more than once", src)
	}
	return Pattern{src: src, segs: segs}, nil
}

// match reports whether path fits p and which domain {domain} bound ("" when the pattern has none). isDomain
// says which names are domains.
func (p Pattern) match(path []string, isDomain func(string) bool) (domain string, ok bool) {
	return matchSegs(p.segs, path, isDomain)
}

func matchSegs(ps []seg, path []string, isDomain func(string) bool) (string, bool) {
	if len(ps) == 0 {
		return "", len(path) == 0
	}
	if ps[0].kind == segDeep {
		for k := 0; k <= len(path); k++ {
			if domain, ok := matchSegs(ps[1:], path[k:], isDomain); ok {
				return domain, true
			}
		}
		return "", false
	}
	if len(path) == 0 {
		return "", false
	}
	bound := ""
	switch ps[0].kind {
	case segLiteral:
		if path[0] != ps[0].lit {
			return "", false
		}
	case segDomain:
		if !isDomain(path[0]) {
			return "", false
		}
		bound = path[0]
	}
	domain, ok := matchSegs(ps[1:], path[1:], isDomain)
	if !ok {
		return "", false
	}
	if domain == "" {
		domain = bound
	}
	return domain, true
}

// segments splits a module-relative package path; the root package "." has none.
func segments(rel string) []string {
	if rel == "." || rel == "" {
		return nil
	}
	return strings.Split(rel, "/")
}

// pathUnder reports whether path is prefix or a package below it.
func pathUnder(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}
