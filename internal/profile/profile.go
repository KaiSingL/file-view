package profile

import (
	"path/filepath"
	"strings"
)

// Rule maps a wildcard pattern to a section header. Patterns follow
// PowerShell -like semantics: * matches any run of characters, ? matches
// one, [a-z] a range, and matching is case-insensitive over the whole
// file name.
type Rule struct {
	Pattern string `json:"pattern"`
	Header  string `json:"header"`
}

// Profile is an ordered set of rules with a name.
type Profile struct {
	Name  string `json:"name"`
	Rules []Rule `json:"rules"`
}

// Match reports whether name matches pattern, PowerShell -like style.
// Empty pattern matches nothing.
func Match(pattern, name string) bool {
	if pattern == "" {
		return false
	}
	return matchFold(strings.ToLower(pattern), strings.ToLower(name))
}

func matchFold(p, s string) bool {
	var pi, si int
	starP, starS := -1, 0
	for si < len(s) {
		switch {
		case pi < len(p) && p[pi] == '*':
			starP, starS = pi, si
			pi++
		case pi < len(p) && p[pi] == '[':
			end := strings.IndexByte(p[pi:], ']')
			if end < 0 {
				return false
			}
			clazz := p[pi+1 : pi+end]
			negate := false
			if strings.HasPrefix(clazz, "!") {
				negate = true
				clazz = clazz[1:]
			}
			if matchClass(clazz, s[si]) == negate {
				return false
			}
			pi += end + 1
			si++
		case pi < len(p) && (p[pi] == '?' || p[pi] == s[si]):
			pi++
			si++
		case starP >= 0:
			pi = starP + 1
			si = starS + 1
			starS = si
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// matchClass reports whether c is in the class expr, like [a-z] or [abc].
func matchClass(expr string, c byte) bool {
	for i := 0; i < len(expr); {
		if i+2 < len(expr) && expr[i+1] == '-' {
			if expr[i] <= c && c <= expr[i+2] {
				return true
			}
			i += 3
		} else {
			if expr[i] == c {
				return true
			}
			i++
		}
	}
	return false
}

// Preview applies the profile's rules to files without writing anything.
// It returns the resulting sections and the files that matched no rule.
// Rules apply first-match-wins: a file matching two patterns lands in the
// first rule's section.
func (p *Profile) Preview(files []string) (sections []Section, unmatched []string) {
	byRule := map[int][]string{}
	for _, f := range files {
		idx := -1
		for i, r := range p.Rules {
			if Match(r.Pattern, filepath.Base(f)) {
				idx = i
				break
			}
		}
		if idx < 0 {
			unmatched = append(unmatched, f)
			continue
		}
		byRule[idx] = append(byRule[idx], f)
	}
	for i, r := range p.Rules {
		if len(byRule[i]) == 0 {
			continue
		}
		sections = append(sections, Section{Header: r.Header, Files: byRule[i]})
	}
	return sections, unmatched
}

// PreviewResult is Preview as a single result value.
func (p *Profile) PreviewResult(files []string) Result {
	sections, unmatched := p.Preview(files)
	return Result{Sections: sections, Unmatched: unmatched}
}

// Section is an output section for preview and apply.
type Section struct {
	Header string
	Files  []string
}
