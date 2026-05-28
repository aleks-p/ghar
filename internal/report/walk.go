package report

import (
	"path"
	"regexp"
	"sort"
	"strings"
)

var usesRe = regexp.MustCompile(`(?m)^\s*(?:-\s+)?uses:\s*['"]?([^'"\s#]+)['"]?`)

// extractUses returns the deduplicated, sorted list of `uses:` references in
// the given workflow/action YAML content.
func extractUses(content string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range strings.Split(content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		m := usesRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		action := strings.Trim(strings.TrimSpace(m[1]), `"'`)
		if action == "" || seen[action] {
			continue
		}
		seen[action] = true
		out = append(out, action)
	}
	sort.Strings(out)
	return out
}

// splitRef returns the part before the last "@" and the version after it.
// For refs without "@", version is empty.
func splitRef(ref string) (base, version string) {
	if at := strings.LastIndex(ref, "@"); at >= 0 {
		return ref[:at], ref[at+1:]
	}
	return ref, ""
}

// externalActionURL turns a `uses:` reference like "actions/checkout@v4" into
// the GitHub URL of its source at that ref. Returns "" for values we can't
// usefully link (docker://..., bare names without org/repo, locals).
func externalActionURL(ref string) string {
	if ref == "" || strings.HasPrefix(ref, "docker://") || strings.HasPrefix(ref, "./") {
		return ""
	}
	pathPart, refPart := ref, ""
	if at := strings.LastIndex(ref, "@"); at >= 0 {
		pathPart, refPart = ref[:at], ref[at+1:]
	}
	parts := strings.Split(pathPart, "/")
	if len(parts) < 2 {
		return ""
	}
	owner, repo := parts[0], parts[1]
	if owner == "" || repo == "" {
		return ""
	}
	sub := strings.Join(parts[2:], "/")
	base := "https://github.com/" + owner + "/" + repo
	branchOrRef := refPart
	if branchOrRef == "" {
		branchOrRef = "HEAD"
	}
	if sub == "" {
		if refPart == "" {
			return base
		}
		return base + "/tree/" + branchOrRef
	}
	kind := "tree"
	if strings.HasSuffix(sub, ".yml") || strings.HasSuffix(sub, ".yaml") {
		kind = "blob"
	}
	return base + "/" + kind + "/" + branchOrRef + "/" + sub
}

var anchorReplacer = strings.NewReplacer(
	"/", "-",
	"@", "-at-",
	".", "-",
	":", "-",
	"_", "-",
	" ", "-",
)

func anchorize(s string) string { return anchorReplacer.Replace(strings.ToLower(s)) }

func isTopLevelWorkflow(p string) bool {
	if !(strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml")) {
		return false
	}
	return strings.HasPrefix(p, ".github/workflows/") &&
		!strings.Contains(strings.TrimPrefix(p, ".github/workflows/"), "/")
}

func baseName(p string) string { return path.Base(p) }

// resolveLocal returns the in-repo path that a `./...` reference points to,
// trying the literal path, then `/action.yml`, then `/action.yaml`.
func (c *repoCtx) resolveLocal(ref string) (string, bool) {
	p := strings.TrimPrefix(ref, "./")
	p = path.Clean(p)
	candidates := []string{p}
	if !(strings.HasSuffix(p, ".yml") || strings.HasSuffix(p, ".yaml")) {
		candidates = append(candidates, p+"/action.yml", p+"/action.yaml")
	}
	for _, c2 := range candidates {
		if _, ok := c.fetchUses(c2); ok {
			return c2, true
		}
	}
	return "", false
}

func (c *repoCtx) anchorFor(p string) string {
	prefix := "local"
	if isTopLevelWorkflow(p) {
		prefix = "workflow"
	}
	return prefix + "-" + anchorize(c.repo.FullName) + "-" + anchorize(p)
}

func (c *repoCtx) makeUse(ref string) Use {
	u := Use{Ref: ref, BaseName: ref}
	if strings.HasPrefix(ref, "./") {
		u.Local = true
		if resolved, ok := c.resolveLocal(ref); ok {
			u.Resolved = true
			u.Anchor = c.anchorFor(resolved)
		}
		return u
	}
	base, ver := splitRef(ref)
	u.Anchor = "action-" + anchorize(base)
	u.ExtURL = externalActionURL(ref)
	u.BaseName = base
	u.BaseURL = externalActionURL(base)
	u.Version = ver
	return u
}

// walkLocals does a BFS over local refs starting from p so every reachable
// local file is fetched and cached.
func (c *repoCtx) walkLocals(startPath string) {
	visited := map[string]bool{}
	queue := []string{startPath}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if visited[p] {
			continue
		}
		visited[p] = true
		uses, ok := c.fetchUses(p)
		if !ok {
			continue
		}
		for _, u := range uses {
			if !strings.HasPrefix(u, "./") {
				continue
			}
			resolved, ok := c.resolveLocal(u)
			if !ok || visited[resolved] {
				continue
			}
			queue = append(queue, resolved)
		}
	}
}

// transitiveExternalFromUses walks the Use graph of a workflow within a repo,
// following local refs, and returns the set of external action refs reached.
func transitiveExternalFromUses(repo Repo, startPath string) map[string]bool {
	usesByPath := map[string][]Use{}
	anchorToPath := map[string]string{}
	for _, wf := range repo.Workflows {
		usesByPath[wf.Path] = wf.Uses
		anchorToPath[wf.Anchor] = wf.Path
	}
	for _, lc := range repo.LocalComponents {
		usesByPath[lc.Path] = lc.Uses
		anchorToPath[lc.Anchor] = lc.Path
	}

	ext := map[string]bool{}
	visited := map[string]bool{}
	queue := []string{startPath}
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if visited[p] {
			continue
		}
		visited[p] = true
		for _, u := range usesByPath[p] {
			if !u.Local {
				ext[u.Ref] = true
				continue
			}
			if !u.Resolved {
				continue
			}
			if next, ok := anchorToPath[u.Anchor]; ok && !visited[next] {
				queue = append(queue, next)
			}
		}
	}
	return ext
}
