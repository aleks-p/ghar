package report

import (
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"sort"
	"strings"
	"sync"
)

type teamRepoEntry struct {
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	DefaultBranch string `json:"default_branch"`
	HTMLURL       string `json:"html_url"`
	Archived      bool   `json:"archived"`
	RoleName      string `json:"role_name"`
	Permissions   struct {
		Admin bool `json:"admin"`
	} `json:"permissions"`
}

type contentItem struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Type string `json:"type"`
}

// Preflight verifies that the `gh` CLI is installed and authenticated, with an
// actionable error if not. Call it once before Build.
func Preflight() error {
	if _, err := exec.LookPath("gh"); err != nil {
		return fmt.Errorf("the `gh` CLI is not installed or not on PATH; install it from https://cli.github.com and run `gh auth login`")
	}
	if _, err := gh("auth", "status"); err != nil {
		return fmt.Errorf("`gh` is not authenticated: run `gh auth login`, or set GH_TOKEN/GITHUB_TOKEN to a token with repo + read:org scopes")
	}
	return nil
}

func gh(args ...string) ([]byte, error) {
	cmd := exec.Command("gh", args...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("gh %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "HTTP 404") || strings.Contains(s, "Not Found")
}

func listTeamAdminRepos(org, teamSlug string) ([]teamRepoEntry, error) {
	out, err := gh("api", "--paginate",
		fmt.Sprintf("/orgs/%s/teams/%s/repos?per_page=100", org, teamSlug))
	if err != nil {
		return nil, err
	}
	var repos []teamRepoEntry
	if err := json.Unmarshal(out, &repos); err != nil {
		return nil, fmt.Errorf("decode team repos: %w", err)
	}
	var admins []teamRepoEntry
	for _, r := range repos {
		if r.Archived {
			continue
		}
		if r.RoleName == "admin" || r.Permissions.Admin {
			admins = append(admins, r)
		}
	}
	sort.Slice(admins, func(i, j int) bool { return admins[i].FullName < admins[j].FullName })
	return admins, nil
}

// fetchRepo loads a single repository's metadata for "owner/repo".
func fetchRepo(fullName string) (teamRepoEntry, error) {
	out, err := gh("api", "/repos/"+fullName)
	if err != nil {
		return teamRepoEntry{}, err
	}
	var r teamRepoEntry
	if err := json.Unmarshal(out, &r); err != nil {
		return teamRepoEntry{}, fmt.Errorf("decode repo: %w", err)
	}
	if r.Archived {
		log.Printf("warn: %s is archived", fullName)
	}
	return r, nil
}

func listWorkflowDir(fullName, branch string) ([]string, error) {
	out, err := gh("api",
		fmt.Sprintf("/repos/%s/contents/.github/workflows?ref=%s", fullName, branch))
	if err != nil {
		if isNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list workflows dir: %w", err)
	}
	var items []contentItem
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, fmt.Errorf("decode workflows dir: %w", err)
	}
	var paths []string
	for _, item := range items {
		if item.Type != "file" {
			continue
		}
		if !strings.HasSuffix(item.Name, ".yml") && !strings.HasSuffix(item.Name, ".yaml") {
			continue
		}
		paths = append(paths, item.Path)
	}
	sort.Strings(paths)
	return paths, nil
}

// repoCtx caches fetched files for a single repo across all workflow lookups.
type repoCtx struct {
	repo   teamRepoEntry
	branch string
	mu     sync.Mutex
	uses   map[string][]string
	found  map[string]bool
}

func newRepoCtx(r teamRepoEntry) *repoCtx {
	branch := r.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return &repoCtx{repo: r, branch: branch, uses: map[string][]string{}, found: map[string]bool{}}
}

func (c *repoCtx) fetchUses(p string) ([]string, bool) {
	c.mu.Lock()
	if u, ok := c.uses[p]; ok {
		exists := c.found[p]
		c.mu.Unlock()
		return u, exists
	}
	c.mu.Unlock()

	content, err := gh("api",
		"-H", "Accept: application/vnd.github.raw",
		fmt.Sprintf("/repos/%s/contents/%s?ref=%s", c.repo.FullName, p, c.branch))
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if !isNotFound(err) {
			log.Printf("  warn: %s/%s: %v", c.repo.FullName, p, err)
		}
		c.uses[p] = nil
		c.found[p] = false
		return nil, false
	}
	u := extractUses(string(content))
	c.uses[p] = u
	c.found[p] = true
	return u, true
}

func processRepo(r teamRepoEntry) Repo {
	ctx := newRepoCtx(r)
	out := Repo{
		FullName:      r.FullName,
		URL:           r.HTMLURL,
		DefaultBranch: ctx.branch,
		Anchor:        "repo-" + anchorize(r.FullName),
	}

	wfPaths, err := listWorkflowDir(r.FullName, ctx.branch)
	if err != nil {
		out.Error = err.Error()
		return out
	}

	for _, p := range wfPaths {
		uses, ok := ctx.fetchUses(p)
		if !ok {
			continue
		}
		refs := make([]Use, 0, len(uses))
		for _, ref := range uses {
			refs = append(refs, ctx.makeUse(ref))
		}
		ctx.walkLocals(p)
		out.Workflows = append(out.Workflows, Workflow{
			Name:   baseName(p),
			Path:   p,
			URL:    fmt.Sprintf("https://github.com/%s/blob/%s/%s", r.FullName, ctx.branch, p),
			Anchor: ctx.anchorFor(p),
			Uses:   refs,
		})
	}
	sort.Slice(out.Workflows, func(i, j int) bool { return out.Workflows[i].Path < out.Workflows[j].Path })

	ctx.mu.Lock()
	var localPaths []string
	for p, found := range ctx.found {
		if !found || isTopLevelWorkflow(p) {
			continue
		}
		localPaths = append(localPaths, p)
	}
	ctx.mu.Unlock()
	sort.Strings(localPaths)
	for _, p := range localPaths {
		uses, _ := ctx.fetchUses(p)
		refs := make([]Use, 0, len(uses))
		for _, ref := range uses {
			refs = append(refs, ctx.makeUse(ref))
		}
		out.LocalComponents = append(out.LocalComponents, LocalComponent{
			Path:   p,
			URL:    fmt.Sprintf("https://github.com/%s/blob/%s/%s", r.FullName, ctx.branch, p),
			Anchor: ctx.anchorFor(p),
			Uses:   refs,
		})
	}
	return out
}
