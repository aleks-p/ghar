// Command ghar generates a report of every GitHub Actions
// reference used across either a team's admin repositories or a single repo.
//
// It requires the `gh` CLI to be installed and authenticated with read access
// to the target organisation. In non-interactive environments, set GH_TOKEN or
// GITHUB_TOKEN to a personal access token / fine-grained token with `repo`
// and `read:org` scopes.
//
// Usage:
//
//	ghar (-admin-team org/team-slug | -repo owner/repo) [flags]
//
// Example:
//
//	ghar -admin-team myorg/platform-team -format html
//	ghar -repo owner/repo -format json | jq '.actions[] | select(.use_count > 5)'
//	ghar -repo owner/repo -exclude actions/checkout,actions/setup-go
//
// Run with -h for the full flag list and JSON schema.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/aleks-p/ghar/internal/render"
	"github.com/aleks-p/ghar/internal/report"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string { return strings.Join(*s, ",") }
func (s *stringSliceFlag) Set(v string) error {
	for _, item := range strings.Split(v, ",") {
		if item = strings.TrimSpace(item); item != "" {
			*s = append(*s, item)
		}
	}
	return nil
}

func usage() {
	w := flag.CommandLine.Output()
	fmt.Fprint(w, `ghar — report every GitHub Actions reference used across a
team's admin repositories, or within a single repository.

It walks each target repo's workflows on the default branch (resolving local
"./..." composite actions and reusable workflows transitively), collects every
"uses:" reference, and reports them two ways: by repository and by action (with
version and publish date).

SCOPE (required — pick exactly one)
  -admin-team org/team-slug   scan every repo the team is an ADMIN of
  -repo       owner/repo      scan a single repository

PREREQUISITES
  Requires the `+"`gh`"+` CLI, authenticated with read access to the org.
    interactive:  gh auth login
    CI / scripts: set GH_TOKEN (or GITHUB_TOKEN) to a token with repo + read:org

USAGE
  ghar (-admin-team org/team-slug | -repo owner/repo) [flags]

OUTPUT
  -format text  (default)  human-readable, written to stdout
  -format json             machine-readable; stable field names, ideal for jq/agents
  -format html             full HTML document; auto-named file unless -output is set
  Use -output - to force any format to stdout.

EXAMPLES
  # Plain-text overview of a team's admin repos
  ghar -admin-team myorg/platform-team

  # Scan a single repository
  ghar -repo owner/repo

  # JSON for programmatic use: actions used in more than 10 places
  ghar -admin-team myorg/platform-team -format json | jq '.actions[] | select(.use_count > 10) | .name'

  # Find every repo+workflow using a specific action
  ghar -repo owner/repo -format json | jq '.actions[] | select(.name=="actions/checkout") | .rows'

  # Shareable HTML report (writes <scope-slug>-actions-report-<timestamp>.html)
  ghar -admin-team myorg/platform-team -format html

  # Ignore every first-party GitHub action (the "actions" org)
  ghar -repo owner/repo -exclude 'actions/*'

JSON SCHEMA (top level)
  {
    "scope", "generated_at",
    "repos":   [ { "full_name", "url", "default_branch",
                   "workflows":[{"path","url","uses":[{"ref","base_name","version","published_at","local","resolved"}]}],
                   "local_components":[ ... same shape ... ], "error" } ],
    "actions": [ { "name", "url", "use_count", "version_count",
                   "rows":[{"version","version_url","published_at","repo","workflow_path","workflow_url"}] } ]
  }

FLAGS
`)
	flag.PrintDefaults()
}

func main() {
	var (
		adminTeam   = flag.String("admin-team", "", "scan every repo this team is an ADMIN of; \"org/team-slug\" (mutually exclusive with -repo)")
		repoFlag    = flag.String("repo", "", "scan a single repository; \"owner/repo\" (mutually exclusive with -admin-team)")
		format      = flag.String("format", "text", "output format: html, text, or json")
		output      = flag.String("output", "", "output file (default: stdout for text/json; auto-named file for html)")
		concurrency = flag.Int("concurrency", 8, "concurrent repo fetches")
		dateWorkers = flag.Int("date-workers", 16, "concurrent commit-date lookups")
		excludes    stringSliceFlag
	)
	flag.Var(&excludes, "exclude", "action names to exclude (repeatable or comma-separated); \"actions/checkout\" drops all versions, \"actions/checkout@v3\" a specific version, \"actions/*\" a whole org (* matches any chars incl. /)")
	flag.Usage = usage
	flag.Parse()

	if (*adminTeam == "") == (*repoFlag == "") {
		fmt.Fprintln(os.Stderr, "error: specify exactly one of -admin-team or -repo")
		flag.Usage()
		os.Exit(2)
	}

	if err := report.Preflight(); err != nil {
		log.Fatalf("%v", err)
	}

	rep, err := report.Build(report.Options{
		AdminTeam:   *adminTeam,
		Repo:        *repoFlag,
		Concurrency: *concurrency,
		DateWorkers: *dateWorkers,
		Excludes:    excludes,
	})
	if err != nil {
		log.Fatalf("build: %v", err)
	}

	outPath := *output
	// HTML is a whole document, not terminal-friendly: when no destination is
	// given, write it to an auto-named file rather than dumping to stdout.
	if outPath == "" && strings.EqualFold(*format, "html") {
		outPath = defaultHTMLName(rep)
	}

	w, closer, err := openOutput(outPath)
	if err != nil {
		log.Fatalf("open output: %v", err)
	}
	defer closer()

	switch strings.ToLower(*format) {
	case "html":
		err = render.HTML(w, rep)
	case "text", "txt":
		err = render.Text(w, rep)
	case "json":
		err = render.JSON(w, rep)
	default:
		log.Fatalf("unknown -format %q (expected html, text, or json)", *format)
	}
	if err != nil {
		log.Fatalf("render: %v", err)
	}

	if outPath != "" && outPath != "-" {
		log.Printf("Wrote %s (%d repos, %d unique external actions)", outPath, len(rep.Repos), len(rep.Actions))
	}
}

// defaultHTMLName builds a filename like
// "myorg-platform-team-actions-report-20260528-131500.html".
func defaultHTMLName(rep *report.Report) string {
	return fmt.Sprintf("%s-actions-report-%s.html", rep.Slug, rep.GeneratedAt.Format("20060102-150405"))
}

func openOutput(path string) (io.Writer, func(), error) {
	if path == "" || path == "-" {
		bw := bufio.NewWriter(os.Stdout)
		return bw, func() { _ = bw.Flush() }, nil
	}
	f, err := os.Create(path)
	if err != nil {
		return nil, nil, fmt.Errorf("create %s: %w", path, err)
	}
	bw := bufio.NewWriter(f)
	return bw, func() {
		_ = bw.Flush()
		_ = f.Close()
	}, nil
}
