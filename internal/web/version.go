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

const (
	Version             = "0.5.4"
	versionCacheTTL     = time.Hour
	versionFailCacheTTL = 5 * time.Minute
)

func newerVersion(latest, current string) bool {
	parse := func(v string) ([3]int, bool) {
		var out [3]int
		parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
		if len(parts) != 3 {
			return out, false
		}
		for i, part := range parts {
			n, err := strconv.Atoi(part)
			if err != nil || n < 0 {
				return out, false
			}
			out[i] = n
		}
		return out, true
	}
	a, okA := parse(latest)
	b, okB := parse(current)
	if !okA || !okB {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}

type latestRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
}

type versionCache struct {
	mu        sync.Mutex
	release   *latestRelease
	checkedAt time.Time
	inFlight  chan struct{}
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

// latestRelease caches GitHub release lookups without holding c.mu across network I/O.
func (s *Server) latestRelease(ctx context.Context) *latestRelease {
	c := &s.version
	for {
		c.mu.Lock()
		ttl := versionCacheTTL
		if c.release == nil {
			ttl = versionFailCacheTTL
		}
		if !c.checkedAt.IsZero() && time.Since(c.checkedAt) < ttl {
			rel := c.release
			c.mu.Unlock()
			return rel
		}
		if ch := c.inFlight; ch != nil {
			c.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return nil
			}
		}
		ch := make(chan struct{})
		c.inFlight = ch
		c.mu.Unlock()

		rel := fetchLatestRelease(context.WithoutCancel(ctx))
		c.mu.Lock()
		c.release, c.checkedAt, c.inFlight = rel, time.Now(), nil
		close(ch)
		c.mu.Unlock()
		return rel
	}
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
