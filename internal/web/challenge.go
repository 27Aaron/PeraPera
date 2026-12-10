// "Reading Challenge" page API: progress query, join, and auto-join for the service's challenges.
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

// challengeAutoJoinKey is the perapera_setting key prefix for the "auto-join next challenge"
// switch, value "1"/"0"; challengeNotifiedStartKey records the startTime of the challenge
// whose completion notification was already sent, for cross-round dedup.
// challengeJoinBackoff is the cooldown after a failed join/query.
const (
	challengeAutoJoinKey      = "challenge_auto_join:"
	challengeNotifiedStartKey = "challenge_notified_start:"
	challengeJoinBackoff      = time.Hour
)

// handleChallengeDetail returns the service's challenge progress for the account
// (version=v3, challengeList[0] is the challenge in progress; an empty array when not
// joined) and the auto-join switch.
// GET /api/accounts/{vid}/challenge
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

// handleChallengeAutoJoin saves the auto-join switch. Body: {"enabled":true}
// When enabled, the scheduler periodically checks and automatically joins the free 21-day
// challenge when none is in progress.
// POST /api/accounts/{vid}/challenge/auto-join
func (s *Server) handleChallengeAutoJoin(w http.ResponseWriter, r *http.Request) {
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
	if err := store.SetSetting(s.db, challengeAutoJoinKey+vid, v); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	state := "关闭"
	if body.Enabled {
		state = "开启"
	}
	s.logf("info", "reading", vid, "挑战自动参与已%s:无进行中的官方挑战时自动报名 21 天免费挑战", state)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled})
}

func (s *Server) challengeAutoJoinOn(vid string) bool {
	v, err := store.GetSetting(s.db, challengeAutoJoinKey+vid)
	return err == nil && v == "1"
}

// handleChallengeHistory returns the account's past challenge results.
// GET /api/accounts/{vid}/challenge/history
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

// handleChallengeJoin joins the free 21-day reading challenge. Body: {"challenge_id":"ChallengeLongTermFree"}
// challenge_id is allowlisted: paid challenges require in-app payment, and an API-only join
// is rejected by the service.
// POST /api/accounts/{vid}/challenge/join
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
	writeJSON(w, http.StatusOK, map[string]any{
		"vid":    vid,
		"result": json.RawMessage(data),
	})
}

// StartChallengeAutoJoinScheduler starts the challenge auto-join loop: the first round runs
// 1 minute after startup, then accounts with the switch enabled are scanned every 5 minutes.
// Same pattern as the weekly reward scheduler, with its own loop so they do not block each other.
func (s *Server) StartChallengeAutoJoinScheduler(ctx context.Context) {
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
		s.autoJoinChallenges(ctx)
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.autoJoinChallenges(ctx)
			}
		}
	}()
}

// autoJoinChallenges runs one auto-join round: query the current challenge and join the next
// one if none is in progress; push a notification when a challenge completes. Failures back
// off per account to avoid repeating failed requests every 5 minutes.
func (s *Server) autoJoinChallenges(ctx context.Context) {
	accounts, err := store.List(s.db)
	if err != nil {
		return
	}
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		if !s.challengeAutoJoinOn(acc.Vid) {
			continue
		}
		if s.challengeBackoffUntil(acc.Vid).After(time.Now()) {
			continue
		}
		s.autoJoinAccount(ctx, acc.Vid)
	}
}

func (s *Server) autoJoinAccount(ctx context.Context, vid string) {
	data, _, err := s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeDetail(ctx, creds)
	})
	if err != nil {
		s.setChallengeBackoff(vid)
		s.logf("warn", "reading", vid, "挑战自动参与:详情查询失败(%v),1 小时后重试", err)
		return
	}
	prog, has, err := upstream.ParseChallengeDetail(data)
	if err != nil {
		return // malformed response, skip silently until next round
	}
	if has {
		if prog.Status == upstream.ChallengeStatusInProgress {
			return
		}
		if prog.Status == upstream.ChallengeStatusSucceeded && s.pushChallengeDoneAndJoin(ctx, vid, prog) {
			return
		}
	}
	// Reaching here means not joined or the challenge ended: join the next one.
	_, _, err = s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.ChallengeJoin(ctx, creds, upstream.ChallengeLongTermFree)
	})
	if errors.Is(err, upstream.ErrChallengeAlreadyJoined) {
		return // server already has a challenge in progress; the local view catches up next round
	}
	if err != nil {
		s.setChallengeBackoff(vid)
		s.logf("warn", "reading", vid, "挑战自动参与:报名失败(%v),1 小时后重试", err)
		return
	}
	s.logf("info", "reading", vid, "挑战自动参与:已自动报名 21 天阅读挑战")
	s.notifyFarmResult(vid, "info", "已自动报名 21 天阅读挑战", "检测到没有进行中的官方挑战,已自动报名下一期(免费);勋章与奖励完成后由官方自动发放。")
}

// pushChallengeDoneAndJoin pushes a notification when a 21-day challenge completes; accounts
// with auto-join enabled join the next one immediately, merging "completed + joined" into one
// push. If joining fails, the message notes that a retry will follow via the regular join
// path. Dedup by that challenge's startTime, so each challenge is pushed once. Returning true
// means this round does not need the regular join path.
func (s *Server) pushChallengeDoneAndJoin(ctx context.Context, vid string, prog upstream.ChallengeProgress) bool {
	key := challengeNotifiedStartKey + vid
	start := strconv.FormatInt(prog.StartTime, 10)
	if v, err := store.GetSetting(s.db, key); err == nil && v == start {
		return false // already pushed before: hand back to the regular flow to fill in join state
	}
	if err := store.SetSetting(s.db, key, start); err != nil {
		return false
	}
	s.logf("info", "reading", vid, "挑战自动参与:21 天阅读挑战已完成,勋章与奖励已发放")
	if !s.challengeAutoJoinOn(vid) {
		// The scheduler only processes accounts with auto-join enabled; this branch is
		// defensive: report completion only, do not join on the user's behalf.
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
		s.logf("warn", "reading", vid, "挑战自动参与:完成后的报名失败(%v),将自动重试", err)
		s.notifyFarmResult(vid, "info", "21 天阅读挑战完成", "本期挑战已完成,勋章与奖励已由官方发放;下一期自动报名失败,将自动重试。")
		return true
	}
	s.logf("info", "reading", vid, "挑战自动参与:本期完成,已自动报名下一期")
	s.notifyFarmResult(vid, "info", "21 天阅读挑战完成", "本期挑战已完成,勋章与奖励已由官方发放;下一期已自动报名,结束后将再次自动报名。")
	return true
}

// setChallengeBackoff / challengeBackoffUntil maintain in-memory failure backoff;
// resetting on restart is harmless and causes at most one extra failed request.
func (s *Server) setChallengeBackoff(vid string) {
	s.challengeMu.Lock()
	defer s.challengeMu.Unlock()
	if s.challengeBackoff == nil {
		s.challengeBackoff = map[string]time.Time{}
	}
	s.challengeBackoff[vid] = time.Now().Add(challengeJoinBackoff)
}

func (s *Server) challengeBackoffUntil(vid string) time.Time {
	s.challengeMu.Lock()
	defer s.challengeMu.Unlock()
	return s.challengeBackoff[vid]
}
