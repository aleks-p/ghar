package report

import (
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"
)

// Options controls a single Build run. Exactly one of AdminTeam or Repo must
// be set.
type Options struct {
	// AdminTeam is an "org/team-slug": scan every repo the team is an admin of.
	AdminTeam string
	// Repo is an "org/repo": scan just that single repository.
	Repo        string
	Concurrency int      // concurrent repo fetches
	DateWorkers int      // concurrent commit-date lookups
	Excludes    []string // see Excluder for matching rules
}

// Build resolves the target repositories (an admin team's repos, or a single
// repo), walks their workflows and local actions, resolves transitive external
// uses, fetches commit dates, and returns a populated *Report.
func Build(opts Options) (*Report, error) {
	if opts.Concurrency <= 0 {
		opts.Concurrency = 8
	}
	if opts.DateWorkers <= 0 {
		opts.DateWorkers = 16
	}
	if (opts.AdminTeam == "") == (opts.Repo == "") {
		return nil, fmt.Errorf("exactly one of AdminTeam or Repo must be set")
	}

	var adminRepos []teamRepoEntry
	var scope, slug string
	if opts.Repo != "" {
		if !strings.Contains(opts.Repo, "/") {
			return nil, fmt.Errorf("invalid repo %q, expected owner/repo", opts.Repo)
		}
		log.Printf("Fetching repo %s...", opts.Repo)
		r, err := fetchRepo(opts.Repo)
		if err != nil {
			return nil, fmt.Errorf("fetch repo: %w", err)
		}
		adminRepos = []teamRepoEntry{r}
		scope = opts.Repo
		slug = anchorize(opts.Repo)
	} else {
		parts := strings.SplitN(opts.AdminTeam, "/", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("invalid admin team %q, expected org/team-slug", opts.AdminTeam)
		}
		log.Printf("Listing repos where team %s is an admin...", opts.AdminTeam)
		var err error
		adminRepos, err = listTeamAdminRepos(parts[0], parts[1])
		if err != nil {
			return nil, fmt.Errorf("list team admin repos: %w", err)
		}
		log.Printf("Found %d admin repos", len(adminRepos))
		scope = opts.AdminTeam + " (admin)"
		slug = anchorize(opts.AdminTeam)
	}

	repos := make([]Repo, len(adminRepos))
	sem := make(chan struct{}, opts.Concurrency)
	var wg sync.WaitGroup
	var counterMu sync.Mutex
	var counter int
	for i, r := range adminRepos {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, r teamRepoEntry) {
			defer wg.Done()
			defer func() { <-sem }()
			counterMu.Lock()
			counter++
			n := counter
			counterMu.Unlock()
			log.Printf("[%d/%d] %s", n, len(adminRepos), r.FullName)
			repos[i] = processRepo(r)
		}(i, r)
	}
	wg.Wait()

	excluder := NewExcluder(opts.Excludes)
	excluder.Apply(repos)

	rowsByBase := buildActionRowsByBase(repos)
	prefetchCommitDates(rowsByBase, opts.DateWorkers)
	annotateActionRowDates(rowsByBase)

	for i := range repos {
		for j := range repos[i].Workflows {
			annotateUseDates(repos[i].Workflows[j].Uses)
		}
		for j := range repos[i].LocalComponents {
			annotateUseDates(repos[i].LocalComponents[j].Uses)
		}
		repos[i].WorkflowRows = workflowRepoRows(repos[i].Workflows)
		repos[i].LocalRows = localRepoRows(repos[i].LocalComponents)
	}

	actions := buildActions(rowsByBase)

	return &Report{
		Scope:       scope,
		Slug:        slug,
		GeneratedAt: time.Now(),
		Repos:       repos,
		Actions:     actions,
	}, nil
}

func buildActionRowsByBase(repos []Repo) map[string][]ActionRow {
	rowsByBase := map[string][]ActionRow{}
	for _, repo := range repos {
		for _, wf := range repo.Workflows {
			ext := transitiveExternalFromUses(repo, wf.Path)
			for fullRef := range ext {
				base, version := splitRef(fullRef)
				rowsByBase[base] = append(rowsByBase[base], ActionRow{
					Version:        version,
					VersionURL:     externalActionURL(fullRef),
					RepoFullName:   repo.FullName,
					RepoAnchor:     repo.Anchor,
					WorkflowPath:   wf.Path,
					WorkflowURL:    wf.URL,
					WorkflowAnchor: wf.Anchor,
				})
			}
		}
	}
	return rowsByBase
}

func annotateActionRowDates(rowsByBase map[string][]ActionRow) {
	for base, rows := range rowsByBase {
		parts := strings.Split(base, "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		for i := range rows {
			if rows[i].Version == "" {
				continue
			}
			rows[i].PublishedAt = fetchCommitDate(parts[0], parts[1], rows[i].Version)
		}
	}
}

func buildActions(rowsByBase map[string][]ActionRow) []Action {
	actions := make([]Action, 0, len(rowsByBase))
	for base, rows := range rowsByBase {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Version != rows[j].Version {
				return rows[i].Version < rows[j].Version
			}
			if rows[i].RepoFullName != rows[j].RepoFullName {
				return rows[i].RepoFullName < rows[j].RepoFullName
			}
			return rows[i].WorkflowPath < rows[j].WorkflowPath
		})
		versions := map[string]struct{}{}
		for _, r := range rows {
			versions[r.Version] = struct{}{}
		}
		actions = append(actions, Action{
			Name:         base,
			Anchor:       "action-" + anchorize(base),
			URL:          externalActionURL(base),
			Rows:         rows,
			UseCount:     len(rows),
			VersionCount: len(versions),
		})
	}
	sort.Slice(actions, func(i, j int) bool { return actions[i].Name < actions[j].Name })
	return actions
}

// rowSource is the per-source input to buildRepoRows.
type rowSource struct {
	path, url, anchor string
	uses              []Use
}

// buildRepoRows turns sources into rowspan-aware rows: the first row of a
// group carries the source columns and SourceRowSpan; continuation rows leave
// them blank.
func buildRepoRows(sources []rowSource) []RepoRow {
	var rows []RepoRow
	for _, s := range sources {
		if len(s.uses) == 0 {
			rows = append(rows, RepoRow{
				SourcePath: s.path, SourceURL: s.url, SourceAnchor: s.anchor,
				SourceRowSpan: 1, NoUses: true,
			})
			continue
		}
		for j, u := range s.uses {
			row := RepoRow{Action: u}
			if j == 0 {
				row.SourcePath = s.path
				row.SourceURL = s.url
				row.SourceAnchor = s.anchor
				row.SourceRowSpan = len(s.uses)
			}
			rows = append(rows, row)
		}
	}
	return rows
}

func workflowRepoRows(wfs []Workflow) []RepoRow {
	sources := make([]rowSource, len(wfs))
	for i, wf := range wfs {
		sources[i] = rowSource{wf.Path, wf.URL, wf.Anchor, wf.Uses}
	}
	return buildRepoRows(sources)
}

func localRepoRows(lcs []LocalComponent) []RepoRow {
	sources := make([]rowSource, len(lcs))
	for i, lc := range lcs {
		sources[i] = rowSource{lc.Path, lc.URL, lc.Anchor, lc.Uses}
	}
	return buildRepoRows(sources)
}
