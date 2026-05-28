package render

import (
	"fmt"
	"io"
	"strings"

	"github.com/aleks-p/ghar/internal/report"
)

// Text writes a human-readable plain text report.
func Text(w io.Writer, r *report.Report) error {
	bw := &bufWriter{w: w}
	bw.printf("# %s GitHub Actions report\n", r.Scope)
	bw.printf("Generated %s. Repos: %d. Unique external actions: %d.\n\n",
		r.GeneratedAt.Format("2006-01-02 15:04:05 MST"), len(r.Repos), len(r.Actions))

	bw.printf("## By repository\n\n")
	for _, repo := range r.Repos {
		bw.printf("### %s\n", repo.FullName)
		if repo.Error != "" {
			bw.printf("  error: %s\n\n", repo.Error)
			continue
		}
		if len(repo.Workflows) == 0 {
			bw.printf("  (no workflows)\n\n")
			continue
		}
		bw.printf("  Workflows:\n")
		for _, wf := range repo.Workflows {
			bw.printf("    %s\n", wf.Path)
			if len(wf.Uses) == 0 {
				bw.printf("      (no uses)\n")
				continue
			}
			for _, u := range wf.Uses {
				bw.printf("      %s\n", formatUse(u))
			}
		}
		if len(repo.LocalComponents) > 0 {
			bw.printf("  Local components:\n")
			for _, lc := range repo.LocalComponents {
				bw.printf("    %s\n", lc.Path)
				if len(lc.Uses) == 0 {
					bw.printf("      (no uses)\n")
					continue
				}
				for _, u := range lc.Uses {
					bw.printf("      %s\n", formatUse(u))
				}
			}
		}
		bw.printf("\n")
	}

	bw.printf("## By action\n\n")
	for _, a := range r.Actions {
		bw.printf("### %s  (%d use%s, %d version%s)\n",
			a.Name, a.UseCount, plural(a.UseCount), a.VersionCount, plural(a.VersionCount))
		for _, row := range a.Rows {
			ver := row.Version
			if ver == "" {
				ver = "(none)"
			}
			date := "          "
			if !row.PublishedAt.IsZero() {
				date = row.PublishedAt.Format("2006-01-02")
			}
			bw.printf("  %-42s  %s  %s — %s\n",
				truncate(ver, 42), date, row.RepoFullName, row.WorkflowPath)
		}
		bw.printf("\n")
	}
	return bw.err
}

type bufWriter struct {
	w   io.Writer
	err error
}

func (b *bufWriter) printf(format string, args ...any) {
	if b.err != nil {
		return
	}
	_, b.err = fmt.Fprintf(b.w, format, args...)
}

func formatUse(u report.Use) string {
	switch {
	case u.Local && u.Resolved:
		return u.Ref + "  (local)"
	case u.Local:
		return u.Ref + "  (unresolved)"
	}
	parts := []string{u.BaseName}
	if u.Version != "" {
		parts = append(parts, "@", u.Version)
	}
	s := strings.Join(parts, "")
	if !u.PublishedAt.IsZero() {
		s += "  " + u.PublishedAt.Format("2006-01-02")
	}
	return s
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
