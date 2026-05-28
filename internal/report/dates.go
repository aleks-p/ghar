package report

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
)

type commitDateKey struct{ owner, repo, ref string }

var (
	commitDateMu    sync.Mutex
	commitDateCache = map[commitDateKey]time.Time{}
)

// fetchCommitDate returns the committer date for owner/repo at ref (sha, tag,
// or branch). Caches results (including misses) by (owner, repo, ref). Returns
// zero time on error or if the ref cannot be resolved.
func fetchCommitDate(owner, repo, ref string) time.Time {
	key := commitDateKey{owner, repo, ref}
	commitDateMu.Lock()
	if t, ok := commitDateCache[key]; ok {
		commitDateMu.Unlock()
		return t
	}
	commitDateMu.Unlock()

	out, err := gh("api", fmt.Sprintf("/repos/%s/%s/commits/%s", owner, repo, ref))
	var t time.Time
	if err == nil {
		var resp struct {
			Commit struct {
				Committer struct {
					Date string `json:"date"`
				} `json:"committer"`
			} `json:"commit"`
		}
		if jerr := json.Unmarshal(out, &resp); jerr == nil {
			t, _ = time.Parse(time.RFC3339, resp.Commit.Committer.Date)
		}
	} else if !isNotFound(err) {
		log.Printf("  warn: commit date %s/%s@%s: %v", owner, repo, ref, err)
	}
	commitDateMu.Lock()
	commitDateCache[key] = t
	commitDateMu.Unlock()
	return t
}

// prefetchCommitDates concurrently warms the cache for every unique
// (owner, repo, version) seen in actionRowsByBase. concurrency caps the
// number of in-flight requests.
func prefetchCommitDates(rowsByBase map[string][]ActionRow, concurrency int) {
	type key struct{ owner, repo, ver string }
	keys := map[key]bool{}
	for base, rows := range rowsByBase {
		parts := strings.Split(base, "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		for _, r := range rows {
			if r.Version == "" {
				continue
			}
			keys[key{parts[0], parts[1], r.Version}] = true
		}
	}
	if len(keys) == 0 {
		return
	}
	log.Printf("Fetching commit dates for %d unique action@version pairs...", len(keys))
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for k := range keys {
		wg.Add(1)
		sem <- struct{}{}
		go func(k key) {
			defer wg.Done()
			defer func() { <-sem }()
			fetchCommitDate(k.owner, k.repo, k.ver)
		}(k)
	}
	wg.Wait()
}

// annotateUseDates populates PublishedAt on each external Use from the
// commit-date cache. fetchCommitDate returns cached values when already known.
func annotateUseDates(uses []Use) {
	for k := range uses {
		u := &uses[k]
		if u.Local || u.Version == "" {
			continue
		}
		parts := strings.Split(u.BaseName, "/")
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		u.PublishedAt = fetchCommitDate(parts[0], parts[1], u.Version)
	}
}
