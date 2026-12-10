package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Version = "0.5.4"

// Compare only the numeric segments of stable versions to avoid false update notices
// for older versions or other tag formats.
func newerVersion(latest, current string) bool {
	parse := func(v string) ([]int, bool) {
		parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
		if len(parts) != 3 {
			return nil, false
		}
		values := make([]int, 3)
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return nil, false
			}
			values[i] = n
		}
		return values, true
	}
	a, ok := parse(latest)
	if !ok {
		return false
	}
	b, ok := parse(current)
	if !ok {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

// Every page open checks the version; the unauthenticated GitHub API allows only 60
// requests per IP per hour, so successes are cached for 1 hour and failures for 5
// minutes to avoid rate limits from multiple tabs or frequent refreshes.
const (
	versionCacheTTL     = time.Hour
	versionFailCacheTTL = 5 * time.Minute
)

type latestRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

type versionCache struct {
	mu        sync.Mutex
	release   *latestRelease
	checkedAt time.Time
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"current_version": Version, "has_update": false, "check_failed": true}
	if rel := s.latestRelease(r.Context()); rel != nil {
		out["latest_version"] = rel.TagName
		out["has_update"] = newerVersion(rel.TagName, Version)
		out["html_url"] = rel.HTMLURL
		out["check_failed"] = false
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) latestRelease(ctx context.Context) *latestRelease {
	c := &s.version
	c.mu.Lock()
	defer c.mu.Unlock()
	ttl := versionCacheTTL
	if c.release == nil {
		ttl = versionFailCacheTTL
	}
	if !c.checkedAt.IsZero() && time.Since(c.checkedAt) < ttl {
		return c.release
	}
	// The result is shared by all requests, so cancellation of a single browser request does not count as a failure.
	c.release, c.checkedAt = fetchLatestRelease(context.WithoutCancel(ctx)), time.Now()
	return c.release
}

func fetchLatestRelease(ctx context.Context) *latestRelease {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/27Aaron/PeraPera/releases/latest", nil)
	if err != nil {
		return nil
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var rel latestRelease
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel) != nil || rel.TagName == "" {
		return nil
	}
	return &rel
}
