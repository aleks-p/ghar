package render

import (
	"fmt"
	"html/template"
	"io"
	"strings"

	"github.com/aleks-p/ghar/internal/report"
)

// HTML writes a single self-contained HTML document.
func HTML(w io.Writer, r *report.Report) error {
	t, err := template.New("report").Funcs(template.FuncMap{
		"hasPrefix": strings.HasPrefix,
		"dict": func(args ...any) (map[string]any, error) {
			if len(args)%2 != 0 {
				return nil, fmt.Errorf("dict: odd number of arguments")
			}
			m := make(map[string]any, len(args)/2)
			for i := 0; i+1 < len(args); i += 2 {
				k, ok := args[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict: non-string key %v", args[i])
				}
				m[k] = args[i+1]
			}
			return m, nil
		},
	}).Parse(htmlTmpl)
	if err != nil {
		return err
	}
	return t.Execute(w, htmlData{
		Scope:     r.Scope,
		Generated: r.GeneratedAt.Format("2006-01-02 15:04:05 MST"),
		Repos:     r.Repos,
		Actions:   r.Actions,
	})
}

type htmlData struct {
	Scope     string
	Generated string
	Repos     []report.Repo
	Actions   []report.Action
}

const htmlTmpl = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<title>{{.Scope}} GitHub Actions report</title>
<style>
  :root { color-scheme: light dark; }
  body { font: 14px/1.5 -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; max-width: 1100px; margin: 2em auto; padding: 0 1em; color: #1a1a1a; }
  h1 { border-bottom: 2px solid #333; padding-bottom: .3em; }
  h2 { margin-top: 2.5em; border-bottom: 1px solid #ccc; padding-bottom: .2em; }
  h3 { margin-top: 1.5em; margin-bottom: .3em; }
  h4 { margin: 1em 0 .3em; color: #555; font-size: 1em; }
  code, .mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .9em; }
  .repo, .action { background: #fafbfc; border: 1px solid #e1e4e8; border-radius: 6px; padding: .6em 1em; margin: .6em 0; }
  .summary { color: #666; font-size: .9em; }
  .toc { background: #f0f4f8; padding: .8em 1em; border-radius: 6px; margin: 1em 0; }
  .toc ul { columns: 2; margin: .3em 0; }
  a { color: #0366d6; text-decoration: none; }
  a:hover { text-decoration: underline; }
  .err { color: #b00020; }
  .badge { display: inline-block; font-size: .7em; padding: 1px 5px; border-radius: 3px; margin-left: .4em; vertical-align: middle; }
  .badge.local { background: #fff3cd; color: #6b5200; }
  .badge.wf { background: #d6e9ff; color: #0c4a87; }
  .badge.unresolved { background: #ffd0d0; color: #800; }
  .anchor { color: #bbb; text-decoration: none; margin-right: .3em; font-weight: normal; }
  .anchor:hover { color: #0366d6; }
  .pin { float: right; font-size: .85em; color: #666; font-weight: normal; }
  a.idx { font-size: .75em; color: #888; text-decoration: none; margin-left: .2em; }
  a.idx:hover { color: #0366d6; text-decoration: underline; }
  table.uses-table { width: 100%; table-layout: fixed; border-collapse: collapse; margin: .4em 0 .2em; }
  table.uses-table col.c-version { width: 320px; }
  table.uses-table col.c-pub { width: 100px; }
  table.uses-table col.c-repo { width: auto; }
  table.uses-table col.c-wf { width: auto; }
  table.uses-table th, table.uses-table td { text-align: left; padding: .25em .6em; border-bottom: 1px solid #eaecef; overflow-wrap: anywhere; }
  table.uses-table th { font-size: .8em; text-transform: uppercase; color: #555; background: #f0f4f8; }
  table.uses-table td { font-size: .9em; vertical-align: top; }
  table.uses-table td:nth-child(1) { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .85em; }
  table.uses-table td:nth-child(2) { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .85em; white-space: nowrap; color: #555; }
  table.uses-table td:nth-child(4) { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .85em; }
  table.repo-table { width: 100%; table-layout: fixed; border-collapse: collapse; margin: .4em 0 .8em; }
  table.repo-table col.rc-source { width: auto; }
  table.repo-table col.rc-action { width: auto; }
  table.repo-table col.rc-version { width: 320px; }
  table.repo-table col.rc-pub { width: 100px; }
  table.repo-table th, table.repo-table td { text-align: left; padding: .25em .6em; border-bottom: 1px solid #eaecef; overflow-wrap: anywhere; vertical-align: top; }
  table.repo-table th { font-size: .8em; text-transform: uppercase; color: #555; background: #f0f4f8; }
  table.repo-table td { font-size: .9em; }
  table.repo-table td.src, table.repo-table td.act, table.repo-table td.ver { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .85em; }
  table.repo-table td.pub { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: .85em; white-space: nowrap; color: #555; }
  @media (prefers-color-scheme: dark) {
    body { background: #0d1117; color: #c9d1d9; }
    .repo, .action { background: #161b22; border-color: #30363d; }
    .toc { background: #161b22; }
    a { color: #58a6ff; }
    h1, h2 { border-color: #30363d; }
    h4 { color: #8b949e; }
    .summary, .pin { color: #8b949e; }
    .anchor { color: #484f58; }
    .badge.local { background: #3a2e00; color: #f0d77a; }
    .badge.wf { background: #0e2c4d; color: #93c5fd; }
    .badge.unresolved { background: #4a1414; color: #fca5a5; }
    table.uses-table th { background: #21262d; color: #8b949e; }
    table.uses-table th, table.uses-table td { border-bottom-color: #30363d; }
    table.repo-table th { background: #21262d; color: #8b949e; }
    table.repo-table th, table.repo-table td { border-bottom-color: #30363d; }
    table.repo-table td.pub { color: #8b949e; }
  }
</style>
</head>
<body>
<h1>{{.Scope}} GitHub Actions report</h1>
<p class="summary">Generated {{.Generated}}. Repos: {{len .Repos}}. Unique external actions: {{len .Actions}}.</p>

<div class="toc">
<strong>Sections</strong>
<ul>
  <li><a href="#by-repo">By repository</a> &mdash; what each repo uses</li>
  <li><a href="#by-action">By action</a> &mdash; where each action is used (transitively)</li>
</ul>
</div>

{{define "actioncell" -}}
{{if .Local -}}
  {{if .Resolved -}}
    <a href="#{{.Anchor}}">{{.Ref}}</a>
    {{- if hasPrefix .Anchor "workflow-" }} <span class="badge wf">reusable workflow</span>{{else}} <span class="badge local">local action</span>{{end}}
  {{- else -}}
    {{.Ref}} <span class="badge unresolved">unresolved</span>
  {{- end -}}
{{else -}}
  {{- if .BaseURL -}}<a href="{{.BaseURL}}">{{.BaseName}}</a>{{- else -}}{{.BaseName}}{{- end -}}
  {{- if .Anchor }} <a class="idx" href="#{{.Anchor}}" title="see all usages">[uses]</a>{{- end -}}
{{- end}}
{{- end}}

{{define "versioncell" -}}
{{if and (not .Local) .Version}}{{if .ExtURL}}<a href="{{.ExtURL}}">{{.Version}}</a>{{else}}{{.Version}}{{end}}{{end}}
{{- end}}

{{define "publishedcell" -}}
{{if and (not .Local) (not .PublishedAt.IsZero)}}{{.PublishedAt.Format "2006-01-02"}}{{end}}
{{- end}}

{{define "repotable" -}}
<table class="repo-table">
  <colgroup><col class="rc-source"><col class="rc-action"><col class="rc-version"><col class="rc-pub"></colgroup>
  <thead><tr><th>{{.Header}}</th><th>Action</th><th>Version</th><th>Published</th></tr></thead>
  <tbody>
    {{range .Rows}}
    <tr{{if .SourceRowSpan}} id="{{.SourceAnchor}}"{{end}}>
      {{- if .SourceRowSpan}}<td class="src" rowspan="{{.SourceRowSpan}}"><a href="{{.SourceURL}}">{{.SourcePath}}</a></td>{{end -}}
      {{if .NoUses}}<td class="summary" colspan="3">No <code>uses:</code> references.</td>{{else}}<td class="act">{{template "actioncell" .Action}}</td><td class="ver">{{template "versioncell" .Action}}</td><td class="pub">{{template "publishedcell" .Action}}</td>{{end}}
    </tr>
    {{end}}
  </tbody>
</table>
{{- end}}

<h2 id="by-repo">By repository</h2>
{{range .Repos}}
<div class="repo">
  <h3 id="{{.Anchor}}"><a class="anchor" href="#{{.Anchor}}">#</a><a href="{{.URL}}">{{.FullName}}</a> <span class="pin">{{len .Workflows}} workflow{{if ne (len .Workflows) 1}}s{{end}}{{if .LocalComponents}}, {{len .LocalComponents}} local{{end}}</span></h3>
  {{if .Error}}<p class="err">Error: {{.Error}}</p>{{end}}
  {{if and (not .Workflows) (not .Error)}}<p class="summary">No workflows.</p>{{end}}

  {{if .Workflows}}<h4>Workflows</h4>{{template "repotable" (dict "Header" "Workflow" "Rows" .WorkflowRows)}}{{end}}
  {{if .LocalComponents}}<h4>Local components</h4>{{template "repotable" (dict "Header" "Local file" "Rows" .LocalRows)}}{{end}}
</div>
{{end}}

<h2 id="by-action">By action</h2>
<p class="summary">External actions only, grouped by action. Usage is transitive (counts workflows that reach the action through local composites or reusable workflows).</p>
{{range .Actions}}
<div class="action">
  <h3 id="{{.Anchor}}"><a class="anchor" href="#{{.Anchor}}">#</a>{{if .URL}}<a href="{{.URL}}"><code>{{.Name}}</code></a>{{else}}<code>{{.Name}}</code>{{end}} <span class="pin">{{.UseCount}} use{{if ne .UseCount 1}}s{{end}} &middot; {{.VersionCount}} version{{if ne .VersionCount 1}}s{{end}}</span></h3>
  <table class="uses-table">
    <colgroup><col class="c-version"><col class="c-pub"><col class="c-repo"><col class="c-wf"></colgroup>
    <thead><tr><th>Version</th><th>Published</th><th>Repo</th><th>Workflow</th></tr></thead>
    <tbody>
      {{range .Rows}}
      <tr>
        <td>{{if .VersionURL}}<a href="{{.VersionURL}}">{{if .Version}}{{.Version}}{{else}}(none){{end}}</a>{{else}}{{if .Version}}{{.Version}}{{else}}(none){{end}}{{end}}</td>
        <td>{{if not .PublishedAt.IsZero}}{{.PublishedAt.Format "2006-01-02"}}{{end}}</td>
        <td><a href="#{{.RepoAnchor}}">{{.RepoFullName}}</a></td>
        <td><a href="#{{.WorkflowAnchor}}">{{.WorkflowPath}}</a></td>
      </tr>
      {{end}}
    </tbody>
  </table>
</div>
{{end}}
</body>
</html>
`
