// API for trial-card campaign auto-claiming (/act/sendinfinite).
package web

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

const actAutoClaimKey = "act_auto_claim:"

func (s *Server) handleActAutoClaim(w http.ResponseWriter, r *http.Request) {
	s.handleBoolSetting(w, r, actAutoClaimKey, "体验卡活动自动领取已%s:扫描热门书单/飙升榜,有可领的自动领取")
}

func (s *Server) actAutoClaimOn(vid string) bool {
	return s.boolSetting(actAutoClaimKey+vid, false)
}

func (s *Server) StartSendInfiniteScheduler(ctx context.Context) {
	s.startPeriodic(ctx, 2*time.Minute, 30*time.Minute, s.claimSendInfiniteOnce)
}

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

func (s *Server) claimSendInfiniteFor(ctx context.Context, vid string, act upstream.SendInfiniteActivity) {
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	state, _, err := withCreds(s, callCtx, vid, func(creds *upstream.Credentials) (upstream.SendInfiniteState, error) {
		return s.client.SendInfiniteQuery(callCtx, creds, act)
	})
	if err != nil {
		s.logf("warn", "reading", vid, "体验卡活动(%s)查询失败: %v", act.Name, err)
		return
	}
	if !state.Claimable() {
		return
	}
	if _, _, err := s.weeklyCall(callCtx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.SendInfiniteReceive(callCtx, creds, act)
	}); err != nil {
		s.logf("warn", "reading", vid, "体验卡活动(%s)领取失败: %v", act.Name, err)
		return
	}
	s.logf("info", "reading", vid, "自动领取体验卡:「%s」+ %d 天", act.Name, state.Days())
}
