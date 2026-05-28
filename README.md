# ghar

A small CLI that reports every GitHub Actions reference used across a set of
repositories — either all the repos a team is an **admin** of, or a single
repo.

It walks each repo's workflows on the default branch, resolves local
`./...` composite actions and reusable workflows transitively, collects every
`uses:` reference, and presents the results two ways:

- **By repository** — what each repo and workflow uses.
- **By action** — where each action is used, grouped by version, with the
  commit date of each pinned version.

Useful for auditing action sprawl, spotting outdated or unpinned versions, and
finding everywhere a given action is referenced before changing or removing it.

## Install

```sh
go install github.com/aleks-p/ghar/cmd/ghar@latest
```

## Prerequisites

Requires the [`gh`](https://cli.github.com) CLI, authenticated with read
access to the target org:

```sh
gh auth login
# or, in CI/containers:
export GH_TOKEN=...   # token with repo + read:org scopes
```

## Usage

Pick exactly one scope: `-admin-team org/team-slug` or `-repo owner/repo`.

```sh
# Plain-text overview of a team's admin repos (default format, prints to stdout)
ghar -admin-team myorg/platform-team

# Scan a single repository
ghar -repo owner/repo

# Shareable HTML report (auto-named <scope>-actions-report-<timestamp>.html)
ghar -admin-team myorg/platform-team -format html

# JSON for programmatic use
ghar -repo owner/repo -format json | jq '.actions[] | select(.use_count > 10) | .name'

# Find everywhere a specific action is used
ghar -repo owner/repo -format json | jq '.actions[] | select(.name=="actions/checkout") | .rows'
```

### Output formats

| Format | Destination | Notes |
| ------ | ----------- | ----- |
| `text` (default) | stdout | human-readable |
| `json` | stdout | stable field names, ideal for `jq` and scripts |
| `html` | auto-named file | self-contained document; use `-output -` to force stdout |

### Excluding actions

`-exclude` drops matching references (repeatable or comma-separated):

```sh
# Drop all versions of one action
ghar -repo owner/repo -exclude actions/checkout

# Drop a specific version
ghar -repo owner/repo -exclude actions/checkout@v3

# Drop a whole org with a glob (* matches any chars, including /)
ghar -repo owner/repo -exclude 'actions/*'
```

Run `ghar -h` for the full flag list and JSON schema.

## License

[MIT](LICENSE)
