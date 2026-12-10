// API for the "My Reading" page: auto-claim switch and scheduler for trial-card campaigns.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

// actAutoClaimKey is the perapera_setting key prefix for the "auto-claim trial-card campaigns" switch; the value is "1"/"0".
const actAutoClaimKey = "act_auto_claim:"

// handleActAutoClaim saves the auto-claim switch. Body: {"enabled":true}
// When enabled, the scheduler periodically scans trial-card campaigns (hot list, soaring
// list) and claims anything available.
// POST /api/accounts/{vid}/act/auto-claim
func (s *Server) handleActAutoClaim(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if _, err := store.Load(s.db, vid); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	v := "0"
	if body.Enabled {
		v = "1"
	}
	if err := store.SetSetting(s.db, actAutoClaimKey+vid, v); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	state := "关闭"
	if body.Enabled {
		state = "开启"
	}
	s.logf("info", "reading", vid, "体验卡活动自动领取已%s:扫描热门书单/飙升榜,有可领的自动领取", state)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled})
}

func (s *Server) actAutoClaimOn(vid string) bool {
	v, err := store.GetSetting(s.db, actAutoClaimKey+vid)
	return err == nil && v == "1"
}

// StartSendInfiniteScheduler starts the trial-card campaign auto-claim loop: the first round
// runs 2 minutes after startup, then accounts with the switch enabled are scanned every 30
// minutes. Campaigns reset daily, so half-hour granularity is timely enough.
func (s *Server) StartSendInfiniteScheduler(ctx context.Context) {
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Minute):
		}
		s.claimSendInfiniteOnce(ctx)
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.claimSendInfiniteOnce(ctx)
			}
		}
	}()
}

// claimSendInfiniteOnce runs one round: for each account with the switch enabled, query each
// campaign and claim it when available, logging the result. Failures are only logged; the
// next round retries naturally.
func (s *Server) claimSendInfiniteOnce(ctx context.Context) {
	accounts, err := store.List(s.db)
	if err != nil {
		return
	}
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		if !s.actAutoClaimOn(acc.Vid) {
			continue
		}
		for _, act := range upstream.SendInfiniteActivities {
			if ctx.Err() != nil {
				return
			}
			s.claimSendInfiniteFor(ctx, acc.Vid, act)
		}
	}
}

// claimSendInfiniteFor handles one campaign for one account: query (with refresh), then claim if available.
func (s *Server) claimSendInfiniteFor(ctx context.Context, vid string, act upstream.SendInfiniteActivity) {
	var state upstream.SendInfiniteState
	if _, _, err := s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		st, err := s.client.SendInfiniteQuery(ctx, creds, act)
		if err != nil {
			return nil, err
		}
		state = st
		return json.RawMessage(`{}`), nil
	}); err != nil {
		s.logf("warn", "reading", vid, "体验卡活动(%s)查询失败: %v", act.Name, err)
		return
	}
	if !state.Claimable() {
		return
	}
	if _, _, err := s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.SendInfiniteReceive(ctx, creds, act)
	}); err != nil {
		s.logf("warn", "reading", vid, "体验卡活动(%s)领取失败: %v", act.Name, err)
		return
	}
	days := state.Days()
	s.logf("info", "reading", vid, "自动领取体验卡:「%s」+ %d 天", act.Name, days)
}
