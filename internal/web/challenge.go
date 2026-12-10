// Official reading challenge API: progress query, history, join, and auto-join scheduler.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

const (
	challengeAutoJoinKey      = "challenge_auto_join:"
	challengeNotifiedStartKey = "challenge_notified_start:"
	challengeJoinBackoff      = time.Hour
)

func (s *Server) handleChallengeDetail(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeDetail(r.Context(), creds)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"vid":       vid,
		"challenge": json.RawMessage(data),
		"auto_join": s.challengeAutoJoinOn(vid),
	})
}

func (s *Server) handleChallengeAutoJoin(w http.ResponseWriter, r *http.Request) {
	s.handleBoolSetting(w, r, challengeAutoJoinKey, "挑战自动参与已%s:无进行中的官方挑战时自动报名 21 天免费挑战")
}

func (s *Server) challengeAutoJoinOn(vid string) bool {
	return s.boolSetting(challengeAutoJoinKey+vid, false)
}

func (s *Server) handleChallengeHistory(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeHistory(r.Context(), creds)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"vid":     vid,
		"history": json.RawMessage(data),
	})
}

func (s *Server) handleChallengeJoin(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	var body struct {
		ChallengeID string `json:"challenge_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if body.ChallengeID != upstream.ChallengeLongTermFree {
		writeErr(w, http.StatusBadRequest, errors.New("参数无效:challenge_id 仅支持 ChallengeLongTermFree(21 天免费挑战)"))
		return
	}
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeJoin(r.Context(), creds, body.ChallengeID)
	})
	if err != nil {
		if errors.Is(err, upstream.ErrChallengeAlreadyJoined) {
			writeErr(w, http.StatusConflict, err)
			return
		}
		writeWeeklyErr(w, err)
		return
	}
	s.logf("info", "reading", vid, "已报名 21 天阅读挑战(免费,完成自动发勋章)")
	writeJSON(w, http.StatusOK, map[string]any{"vid": vid, "result": json.RawMessage(data)})
}

func (s *Server) StartChallengeAutoJoinScheduler(ctx context.Context) {
	s.startPeriodic(ctx, time.Minute, 5*time.Minute, s.autoJoinChallenges)
}

func (s *Server) autoJoinChallenges(ctx context.Context) {
	accounts, err := store.List(s.db)
	if err != nil {
		return
	}
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		if !s.challengeAutoJoinOn(acc.Vid) || s.challengeBackoffUntil(acc.Vid).After(time.Now()) {
			continue
		}
		s.autoJoinAccount(ctx, acc.Vid)
	}
}

func (s *Server) autoJoinAccount(ctx context.Context, vid string) {
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	data, _, err := s.weeklyCall(callCtx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeDetail(callCtx, creds)
	})
	if err != nil {
		s.setChallengeBackoff(vid)
		s.logf("warn", "reading", vid, "挑战自动参与:详情查询失败(%v),1 小时后重试", err)
		return
	}
	prog, has, err := upstream.ParseChallengeDetail(data)
	if err != nil {
		return
	}
	if has {
		if prog.Status == upstream.ChallengeStatusInProgress {
			return
		}
		if prog.Status == upstream.ChallengeStatusSucceeded && s.pushChallengeDoneAndJoin(callCtx, vid, prog) {
			return
		}
	}
	_, _, err = s.weeklyCall(callCtx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeJoin(callCtx, creds, upstream.ChallengeLongTermFree)
	})
	if errors.Is(err, upstream.ErrChallengeAlreadyJoined) {
		return
	}
	if err != nil {
		s.setChallengeBackoff(vid)
		s.logf("warn", "reading", vid, "挑战自动参与:报名失败(%v),1 小时后重试", err)
		return
	}
	s.logf("info", "reading", vid, "挑战自动参与:已自动报名 21 天阅读挑战")
	s.notifyFarmResult(vid, "info", "已自动报名 21 天阅读挑战", "检测到没有进行中的官方挑战,已自动报名下一期(免费);勋章与奖励完成后由官方自动发放。")
}

func (s *Server) pushChallengeDoneAndJoin(ctx context.Context, vid string, prog upstream.ChallengeProgress) bool {
	key := challengeNotifiedStartKey + vid
	start := strconv.FormatInt(prog.StartTime, 10)
	if v, err := store.GetSetting(s.db, key); err == nil && v == start {
		return false
	}
	if err := store.SetSetting(s.db, key, start); err != nil {
		return false
	}
	s.logf("info", "reading", vid, "挑战自动参与:21 天阅读挑战已完成,勋章与奖励已发放")
	if !s.challengeAutoJoinOn(vid) {
		s.notifyFarmResult(vid, "info", "21 天阅读挑战完成", "本期挑战已完成,勋章与奖励已由官方发放。")
		return true
	}
	_, _, err := s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeJoin(ctx, creds, upstream.ChallengeLongTermFree)
	})
	if errors.Is(err, upstream.ErrChallengeAlreadyJoined) {
		s.notifyFarmResult(vid, "info", "21 天阅读挑战完成", "本期挑战已完成,勋章与奖励已由官方发放;下一期已在进行中。")
		return true
	}
	if err != nil {
		s.setChallengeBackoff(vid)
		s.logf("warn", "reading", vid, "挑战自动参与:完成后的报名失败(%v),将自动重试", err)
		s.notifyFarmResult(vid, "info", "21 天阅读挑战完成", "本期挑战已完成,勋章与奖励已由官方发放;下一期自动报名失败,将自动重试。")
		return true
	}
	s.logf("info", "reading", vid, "挑战自动参与:本期完成,已自动报名下一期")
	s.notifyFarmResult(vid, "info", "21 天阅读挑战完成", "本期挑战已完成,勋章与奖励已由官方发放;下一期已自动报名,结束后将再次自动报名。")
	return true
}

func (s *Server) setChallengeBackoff(vid string) {
	s.challengeMu.Lock()
	if s.challengeBackoff == nil {
		s.challengeBackoff = map[string]time.Time{}
	}
	s.challengeBackoff[vid] = time.Now().Add(challengeJoinBackoff)
	s.challengeMu.Unlock()
}

func (s *Server) clearChallengeBackoff(vid string) {
	s.challengeMu.Lock()
	delete(s.challengeBackoff, vid)
	s.challengeMu.Unlock()
}

func (s *Server) challengeBackoffUntil(vid string) time.Time {
	s.challengeMu.Lock()
	defer s.challengeMu.Unlock()
	return s.challengeBackoff[vid]
}
