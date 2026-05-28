package report

import (
	"regexp"
	"strings"
)

// Excluder decides whether a `uses:` reference should be dropped from the
// report.
//
// A pattern containing "@" matches the full ref (e.g. "actions/checkout@v3");
// otherwise it matches the base name (everything before the last "@"), so
// "actions/checkout" hides every version.
//
// A pattern containing "*" is treated as a glob where "*" matches any run of
// characters, including "/". So "actions/*" excludes every action in the
// "actions" org, and "*/checkout" excludes checkout from any org.
type Excluder struct {
	fullExact map[string]bool
	baseExact map[string]bool
	fullGlob  []*regexp.Regexp
	baseGlob  []*regexp.Regexp
}

func NewExcluder(patterns []string) *Excluder {
	e := &Excluder{fullExact: map[string]bool{}, baseExact: map[string]bool{}}
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		isFull := strings.Contains(p, "@")
		if strings.Contains(p, "*") {
			re := globToRegexp(p)
			if isFull {
				e.fullGlob = append(e.fullGlob, re)
			} else {
				e.baseGlob = append(e.baseGlob, re)
			}
			continue
		}
		if isFull {
			e.fullExact[p] = true
		} else {
			e.baseExact[p] = true
		}
	}
	return e
}

func (e *Excluder) empty() bool {
	return e == nil || (len(e.fullExact) == 0 && len(e.baseExact) == 0 &&
		len(e.fullGlob) == 0 && len(e.baseGlob) == 0)
}

func (e *Excluder) Matches(ref string) bool {
	if e.empty() {
		return false
	}
	if e.fullExact[ref] {
		return true
	}
	for _, re := range e.fullGlob {
		if re.MatchString(ref) {
			return true
		}
	}
	base, _ := splitRef(ref)
	if e.baseExact[base] {
		return true
	}
	for _, re := range e.baseGlob {
		if re.MatchString(base) {
			return true
		}
	}
	return false
}

// Apply prunes excluded uses from every workflow and local component in repos.
func (e *Excluder) Apply(repos []Repo) {
	if e.empty() {
		return
	}
	filter := func(uses []Use) []Use {
		out := uses[:0]
		for _, u := range uses {
			if e.Matches(u.Ref) {
				continue
			}
			out = append(out, u)
		}
		return out
	}
	for i := range repos {
		for j := range repos[i].Workflows {
			repos[i].Workflows[j].Uses = filter(repos[i].Workflows[j].Uses)
		}
		for j := range repos[i].LocalComponents {
			repos[i].LocalComponents[j].Uses = filter(repos[i].LocalComponents[j].Uses)
		}
	}
}

// globToRegexp compiles a glob (only "*" is special, matching any run of
// characters including "/") into an anchored regexp.
func globToRegexp(glob string) *regexp.Regexp {
	parts := strings.Split(glob, "*")
	for i := range parts {
		parts[i] = regexp.QuoteMeta(parts[i])
	}
	return regexp.MustCompile("^" + strings.Join(parts, ".*") + "$")
}
