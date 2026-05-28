// Package report collects GitHub Actions usage data across a team's
// repositories and exposes typed structures suitable for rendering.
package report

import "time"

// Report is the top-level result returned by Build.
type Report struct {
	// Scope describes what was scanned, e.g. "myorg/platform-team (admin)"
	// for a team or "owner/repo" for a single repo.
	Scope       string    `json:"scope"`
	Slug        string    `json:"-"` // filesystem-safe form of Scope, for output filenames
	GeneratedAt time.Time `json:"generated_at"`
	Repos       []Repo    `json:"repos"`
	Actions     []Action  `json:"actions"`
}

// Repo is one repository the team has admin access to.
type Repo struct {
	FullName        string           `json:"full_name"`
	URL             string           `json:"url"`
	DefaultBranch   string           `json:"default_branch"`
	Anchor          string           `json:"-"`
	Workflows       []Workflow       `json:"workflows,omitempty"`
	LocalComponents []LocalComponent `json:"local_components,omitempty"`
	WorkflowRows    []RepoRow        `json:"-"`
	LocalRows       []RepoRow        `json:"-"`
	Error           string           `json:"error,omitempty"`
}

// Workflow is a top-level file under .github/workflows.
type Workflow struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	URL    string `json:"url"`
	Anchor string `json:"-"`
	Uses   []Use  `json:"uses,omitempty"`
}

// LocalComponent is any in-repo file referenced via "./..." that is not a
// top-level workflow (typically composite action.yml files).
type LocalComponent struct {
	Path   string `json:"path"`
	URL    string `json:"url"`
	Anchor string `json:"-"`
	Uses   []Use  `json:"uses,omitempty"`
}

// Use is a single `uses:` reference from a workflow or composite action file.
type Use struct {
	Ref         string    `json:"ref"`
	Anchor      string    `json:"-"`
	ExtURL      string    `json:"ext_url,omitempty"`
	BaseName    string    `json:"base_name,omitempty"`
	BaseURL     string    `json:"base_url,omitempty"`
	Version     string    `json:"version,omitempty"`
	PublishedAt time.Time `json:"published_at,omitempty"`
	Local       bool      `json:"local,omitempty"`
	Resolved    bool      `json:"resolved,omitempty"`
}

// RepoRow is one rendered row in a per-repo table. When a source (workflow or
// local file) has multiple uses, the first row carries SourceRowSpan and the
// source columns; subsequent rows leave SourceRowSpan==0 and Source* empty.
type RepoRow struct {
	SourcePath    string
	SourceURL     string
	SourceAnchor  string
	SourceRowSpan int
	NoUses        bool
	Action        Use
}

// Action groups all uses of a single action across versions.
type Action struct {
	Name         string      `json:"name"`
	Anchor       string      `json:"-"`
	URL          string      `json:"url,omitempty"`
	Rows         []ActionRow `json:"rows"`
	UseCount     int         `json:"use_count"`
	VersionCount int         `json:"version_count"`
}

// ActionRow is a single (version, repo, workflow) usage of an action.
type ActionRow struct {
	Version        string    `json:"version,omitempty"`
	VersionURL     string    `json:"version_url,omitempty"`
	PublishedAt    time.Time `json:"published_at,omitempty"`
	RepoFullName   string    `json:"repo"`
	RepoAnchor     string    `json:"-"`
	WorkflowPath   string    `json:"workflow_path"`
	WorkflowURL    string    `json:"workflow_url"`
	WorkflowAnchor string    `json:"-"`
}
