package web

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

// handleAccountDetails returns account details (user info, membership card, shelf).
//
// GET serves from the database cache with millisecond latency; POST forces a fetch from
// upstream and updates the cache. The frontend "refresh data" button uses POST. When no
// cache exists, GET also fetches from upstream and persists the result.
func (s *Server) handleAccountDetails(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	c, err := store.Load(s.db, vid)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}

	if r.Method != http.MethodPost && c.Profile != "" && c.Card != "" && c.Shelf != "" {
		resp := map[string]any{
			"vid":       vid,
			"remark":    c.Remark,
			"user":      json.RawMessage(c.Profile),
			"card":      json.RawMessage(c.Card),
			"books":     json.RawMessage(c.Shelf),
			"cached_at": c.DetailsCachedAt,
			"running":   s.farmRunning(vid),
		}
		if cfg, rerr := store.GetReadingConfig(s.db, vid); rerr == nil {
			resp["reading"] = cfg
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	// Refreshes during collection are persisted by OnRefresh.
	d, err := s.client.Details(r.Context(), toUpstream(c))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	persistDetails(s.db, vid, d)

	writeJSON(w, http.StatusOK, map[string]any{
		"vid":       vid,
		"remark":    c.Remark,
		"user":      d.User,
		"card":      d.Card,
		"books":     d.Shelf,
		"errors":    d.Errs,
		"cached_at": time.Now().Unix(),
		"reading":   mustReadingConfig(s.db, vid),
		"running":   s.farmRunning(vid),
	})
}

// persistDetails writes collected results to the details and profile caches; failed items go into d.Errs.
// A cache write failure does not affect this response; the frontend can force a refresh next time.
func persistDetails(db *sql.DB, vid string, d *upstream.Details) {
	var shelfJSON []byte
	if _, failed := d.Errs["shelf"]; !failed {
		// Pass nil when the shelf fetch failed, preserving the old cache instead of writing an empty shelf.
		shelfJSON, _ = json.Marshal(d.Shelf)
	}
	if err := store.SaveDetailsCache(db, vid, d.User, d.Card, shelfJSON); err != nil {
		d.Errs["cache"] = "缓存写入失败: " + err.Error()
	}
	// Also update the display name/avatar cache (separate from the details cache, used by the list page).
	if len(d.User) > 0 {
		if err := saveProfile(db, vid, d.User); err != nil {
			d.Errs["profile"] = "保存用户资料失败"
		}
	}
}

func mustReadingConfig(db *sql.DB, vid string) *store.ReadingConfig {
	cfg, err := store.GetReadingConfig(db, vid)
	if err != nil {
		return store.DefaultReadingConfig(vid)
	}
	return cfg
}
