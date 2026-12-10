// "My Reading" page API: weekly reading reward queries, claims, and auto-claim reservations.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

// weeklyClaimPrefKey is the perapera_setting key prefix for an account's reward reservations,
// with JSON values of {"levelID": prizeType}.
const weeklyClaimPrefKey = "weekly_claim_pref:"

// handleWeeklyRewards returns the account's weekly reading rewards, reading stats, and claim reservations.
// GET /api/accounts/{vid}/weekly
func (s *Server) handleWeeklyRewards(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	data, c, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.WeeklyExchange(r.Context(), creds, 0, 0, 0)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"vid":    vid,
		"weekly": json.RawMessage(data),
		// The infiniteCard field in weekly/exchange does not reflect the real card state,
		// so use the membership card info in the details cache for remaining unlimited-card days.
		"card":     memberCardView(c.Card),
		"prefs":    s.weeklyClaimPrefs(vid),
		"act_auto": s.actAutoClaimOn(vid),
	})
}

// handleAccountBalance returns the account's book coin balance (including gift coins).
// GET /api/accounts/{vid}/balance
func (s *Server) handleAccountBalance(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.PayBalance(r.Context(), creds)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	var b struct {
		Balance     float64 `json:"balance"`
		GiftBalance float64 `json:"giftBalance"`
	}
	if err := json.Unmarshal(data, &b); err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("书币余额响应解析失败: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"vid":          vid,
		"balance":      b.Balance,
		"gift_balance": b.GiftBalance,
	})
}

// handleWeeklyClaim claims one reward level. Body: {"award_level_id":5,"choice_type":1}
// choice_type: 1=trial-card days, 2=book coins. A successful claim also saves the
// reservation, so the same choice is claimed automatically every week.
// POST /api/accounts/{vid}/weekly/claim
func (s *Server) handleWeeklyClaim(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	var body struct {
		AwardLevelID int `json:"award_level_id"`
		ChoiceType   int `json:"choice_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if body.AwardLevelID <= 0 || (body.ChoiceType != upstream.AwardChoiceCard && body.ChoiceType != upstream.AwardChoiceBookCoin) {
		writeErr(w, http.StatusBadRequest, errors.New("参数无效:需要 award_level_id 与 choice_type(1=体验卡,2=书币)"))
		return
	}
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.WeeklyExchange(r.Context(), creds, body.AwardLevelID, body.ChoiceType, 1)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	// Claiming selects it: the scheduler then automatically claims the same choice each week
	// once it becomes available.
	if err := s.saveWeeklyClaimPref(vid, body.AwardLevelID, body.ChoiceType); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.logf("info", "reading", vid, "保存周奖励领取设置:档位 %d → %s(达成后自动领取)", body.AwardLevelID, weeklyChoiceName(body.ChoiceType))
	writeJSON(w, http.StatusOK, map[string]any{
		"vid":    vid,
		"result": json.RawMessage(data),
	})
}

// handleWeeklyPref only saves/changes the reservation without claiming immediately (for levels not yet reached).
// POST /api/accounts/{vid}/weekly/pref
func (s *Server) handleWeeklyPref(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	var body struct {
		AwardLevelID int `json:"award_level_id"`
		ChoiceType   int `json:"choice_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if body.AwardLevelID <= 0 || (body.ChoiceType != upstream.AwardChoiceCard && body.ChoiceType != upstream.AwardChoiceBookCoin) {
		writeErr(w, http.StatusBadRequest, errors.New("参数无效:需要 award_level_id 与 choice_type(1=体验卡,2=书币)"))
		return
	}
	if _, err := store.Load(s.db, vid); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := s.saveWeeklyClaimPref(vid, body.AwardLevelID, body.ChoiceType); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.logf("info", "reading", vid, "保存周奖励领取设置:档位 %d → %s(达成后自动领取)", body.AwardLevelID, weeklyChoiceName(body.ChoiceType))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "prefs": s.weeklyClaimPrefs(vid)})
}

// weeklyClaimPrefs reads the account's reward reservations; returns an empty map when there are none.
func (s *Server) weeklyClaimPrefs(vid string) map[string]int {
	v, err := store.GetSetting(s.db, weeklyClaimPrefKey+vid)
	if err != nil || v == "" {
		return map[string]int{}
	}
	prefs := map[string]int{}
	if json.Unmarshal([]byte(v), &prefs) != nil {
		return map[string]int{}
	}
	return prefs
}

func (s *Server) saveWeeklyClaimPref(vid string, level, choice int) error {
	prefs := s.weeklyClaimPrefs(vid)
	prefs[strconv.Itoa(level)] = choice
	b, err := json.Marshal(prefs)
	if err != nil {
		return err
	}
	return store.SetSetting(s.db, weeklyClaimPrefKey+vid, string(b))
}

// StartWeeklyClaimScheduler starts the auto-claim loop: the first round runs 30 seconds
// after startup, then accounts with reservations are scanned every 5 minutes; once a reward
// is reached (status=1), it is claimed per the reservation and logged.
func (s *Server) StartWeeklyClaimScheduler(ctx context.Context) {
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		s.autoClaimOnce(ctx)
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.autoClaimOnce(ctx)
			}
		}
	}()
}

func (s *Server) autoClaimOnce(ctx context.Context) {
	accounts, err := store.List(s.db)
	if err != nil {
		return
	}
	for _, acc := range accounts {
		if ctx.Err() != nil {
			return
		}
		prefs := s.weeklyClaimPrefs(acc.Vid)
		if len(prefs) == 0 {
			continue
		}
		data, _, err := s.weeklyCall(ctx, acc.Vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
			return s.client.WeeklyExchange(ctx, creds, 0, 0, 0)
		})
		if err != nil {
			continue // query failed (expired credentials etc.): skip silently and retry next round
		}
		var rw upstream.WeeklyRewards
		if json.Unmarshal(data, &rw) != nil {
			continue
		}
		for _, a := range slices.Concat(rw.ReadtimeAwards, rw.ReaddayAwards, rw.ReadgoalAwards) {
			if a.AwardStatus != upstream.AwardStatusClaimable {
				continue
			}
			// Skip levels the service rejected this week: log dedup alone cannot prevent
			// doomed requests, and an account flagged by risk control is not worth hitting
			// again every 5 minutes.
			if s.weeklyBlocked(acc.Vid, a.AwardLevelID) {
				continue
			}
			choice, ok := prefs[strconv.Itoa(a.AwardLevelID)]
			if !ok {
				continue
			}
			if _, _, err := s.weeklyCall(ctx, acc.Vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
				return s.client.WeeklyExchange(ctx, creds, a.AwardLevelID, choice, 1)
			}); err != nil {
				if errors.Is(err, upstream.ErrAwardChoiceRejected) {
					// The service rejected this level's prize choice (e.g. claiming 7 days of
					// book coins in an E-Ink session, issue #102): mark it rejected for this
					// week; later rounds are blocked by weeklyBlocked before claiming, until
					// the next weekly window resets.
					s.markWeeklyBlocked(acc.Vid, a.AwardLevelID)
					s.logf("warn", "reading", acc.Vid,
						"自动领取被官方拒绝(%s → %s): 本周内不再重试;可将该档偏好改为体验卡继续自动领取,或在手机 App 内手动领取书币;保留偏好,官方恢复后自动生效",
						a.AwardLevelDesc, weeklyChoiceName(choice))
					continue
				}
				s.logf("warn", "reading", acc.Vid, "自动领取失败(%s): %v", a.AwardLevelDesc, err)
				continue
			}
			logMsg := fmt.Sprintf("自动领取周阅读奖励:%s → %s", a.AwardLevelDesc, weeklyChoiceName(choice))
			// When claiming book coins, include the current balance for reconciliation; a
			// failed query does not affect the claim log.
			if choice == upstream.AwardChoiceBookCoin {
				if bal, _, err := s.weeklyCall(ctx, acc.Vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
					return s.client.PayBalance(ctx, creds)
				}); err == nil {
					var b struct {
						Balance     float64 `json:"balance"`
						GiftBalance float64 `json:"giftBalance"`
					}
					if json.Unmarshal(bal, &b) == nil {
						logMsg += fmt.Sprintf(",当前余额 %s(+赠币 %s)", fmtCoin(b.Balance), fmtCoin(b.GiftBalance))
					}
				}
			}
			s.logf("info", "reading", acc.Vid, "%s", logMsg)
		}
	}
}

func weeklyChoiceName(choice int) string {
	if choice == upstream.AwardChoiceCard {
		return "体验卡"
	}
	return "书币"
}

// weeklyBlocked reports whether the service rejected this account's level this week
// (pre-check before claiming); the mark expires after the week, allowing retries again.
func (s *Server) weeklyBlocked(vid string, level int) bool {
	year, week := time.Now().ISOWeek()
	key := fmt.Sprintf("%s|%d", vid, level)
	s.weeklyBlockMu.Lock()
	defer s.weeklyBlockMu.Unlock()
	return s.weeklyBlocks[key] == strconv.Itoa(year)+"-W"+strconv.Itoa(week)
}

// markWeeklyBlocked marks the account's level as rejected this week. The weeklyBlocked
// pre-check before claiming prevents a second claim attempt in the same window, so this
// runs only once per level per week.
func (s *Server) markWeeklyBlocked(vid string, level int) {
	year, week := time.Now().ISOWeek()
	key := fmt.Sprintf("%s|%d", vid, level)
	s.weeklyBlockMu.Lock()
	defer s.weeklyBlockMu.Unlock()
	if s.weeklyBlocks == nil {
		s.weeklyBlocks = map[string]string{}
	}
	s.weeklyBlocks[key] = strconv.Itoa(year) + "-W" + strconv.Itoa(week)
}

// fmtCoin formats book coin amounts: upstream balances carry decimals (e.g. 1.00);
// drop redundant trailing zeros (1.00 -> 1, 0.50 -> 0.5).
func fmtCoin(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// weeklyCall loads the account credentials and executes op; on session expiry it refreshes,
// persists, and retries once. It returns the raw response and the loaded account (including
// the details cache, used to compute unlimited-card state).
func (s *Server) weeklyCall(ctx context.Context, vid string, op func(*upstream.Credentials) (json.RawMessage, error)) (json.RawMessage, *store.Credential, error) {
	c, err := store.Load(s.db, vid)
	if err != nil {
		return nil, nil, err
	}
	creds := toUpstream(c)
	data, err := op(creds)
	if errors.Is(err, upstream.ErrSessionExpired) {
		// Refresh results are persisted by client.OnRefresh.
		next, rerr := s.client.Refresh(ctx, creds)
		if rerr != nil {
			return nil, nil, fmt.Errorf("会话已过期且续期失败: %w", rerr)
		}
		data, err = op(next)
	}
	if err != nil {
		return nil, nil, err
	}
	return data, c, nil
}

// weeklyRewardSummary summarizes the weekly reward status for levels the account has
// selected, for the appendix of the "reading done today" push: one line per level as
// "level -> prize, status". Returns an empty string when nothing is selected or the query
// fails; the push falls back to pure reading content rather than blocking on a reward
// status query failure.
func (s *Server) weeklyRewardSummary(vid string) string {
	prefs := s.weeklyClaimPrefs(vid)
	if len(prefs) == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	data, _, err := s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.WeeklyExchange(ctx, creds, 0, 0, 0)
	})
	if err != nil {
		return ""
	}
	var rw upstream.WeeklyRewards
	if json.Unmarshal(data, &rw) != nil {
		return ""
	}
	var lines []string
	for _, a := range slices.Concat(rw.ReadtimeAwards, rw.ReaddayAwards, rw.ReadgoalAwards) {
		choice, ok := prefs[strconv.Itoa(a.AwardLevelID)]
		if !ok {
			continue
		}
		num := 0
		for _, c := range a.AwardChoices {
			if c.ChoiceType == choice {
				num = c.AwardNum
				break
			}
		}
		name := weeklyChoiceName(choice)
		switch {
		case num > 0 && choice == upstream.AwardChoiceCard:
			name = fmt.Sprintf("体验卡 %d 天", num)
		case num > 0:
			name = fmt.Sprintf("书币 %d 个", num)
		}
		var state string
		switch a.AwardStatus {
		case upstream.AwardStatusClaimed:
			state = "已领取"
		case upstream.AwardStatusClaimable:
			state = "达成,将自动领取"
		default:
			state = a.AwardStatusDesc
			if state == "" {
				state = "未达成"
			}
		}
		lines = append(lines, fmt.Sprintf("· %s → %s,%s", a.AwardLevelDesc, name, state))
	}
	return strings.Join(lines, "\n")
}

// weeklyCardView is the remaining trial-card state, computed from the membership card info
// in the details cache.
type weeklyCardView struct {
	Has       bool  `json:"has"`  // whether an unexpired trial card exists
	Days      int   `json:"days"` // remaining full days (rounded down)
	RemainSec int64 `json:"remain_seconds"`
	ExpiredAt int64 `json:"expired_at"` // expiry timestamp (seconds)
}

// memberCardView parses the membership card JSON from the details cache
// ({expired,expiredTime,remainTime,startTime}); returns the zero value (has=false) when the
// cache is empty or unparseable, and the frontend falls back to the infinite-card field in
// the weekly response.
func memberCardView(raw string) weeklyCardView {
	var mc struct {
		Expired     int   `json:"expired"`
		ExpiredTime int64 `json:"expiredTime"`
		RemainTime  int64 `json:"remainTime"`
	}
	if raw == "" || json.Unmarshal([]byte(raw), &mc) != nil {
		return weeklyCardView{}
	}
	has := mc.Expired == 0 && mc.RemainTime > 0
	return weeklyCardView{
		Has:       has,
		Days:      int(mc.RemainTime / 86400),
		RemainSec: mc.RemainTime,
		ExpiredAt: mc.ExpiredTime,
	}
}

func writeWeeklyErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeErr(w, http.StatusBadGateway, err)
}
