package web

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

func (s *Server) handleAccountDetails(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	c := s.loadAccount(w, vid)
	if c == nil {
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
			resp["reading"] = s.readingConfigView(cfg)
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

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
		"reading":   s.readingConfigView(mustReadingConfig(s.db, vid)),
		"running":   s.farmRunning(vid),
	})
}

func persistDetails(db *sql.DB, vid string, d *upstream.Details) {
	var shelfJSON []byte
	if _, failed := d.Errs["shelf"]; !failed {
		shelfJSON, _ = json.Marshal(d.Shelf)
	}
	if err := store.SaveDetailsCache(db, vid, d.User, d.Card, shelfJSON); err != nil {
		d.Errs["cache"] = "缓存写入失败: " + err.Error()
	}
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
