// Weekly reading rewards API: queries, claims, preferences, and auto-claim scheduler.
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

const weeklyClaimPrefKey = "weekly_claim_pref:"

type coinBalance struct {
	Balance     float64 `json:"balance"`
	GiftBalance float64 `json:"giftBalance"`
}

func decodeWeeklyChoice(r *http.Request) (levelID, choiceType int, err error) {
	var body struct {
		AwardLevelID int `json:"award_level_id"`
		ChoiceType   int `json:"choice_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return 0, 0, errors.New("请求体不是 JSON")
	}
	if body.AwardLevelID <= 0 || (body.ChoiceType != upstream.AwardChoiceCard && body.ChoiceType != upstream.AwardChoiceBookCoin) {
		return 0, 0, errors.New("参数无效:需要 award_level_id 与 choice_type(1=体验卡,2=书币)")
	}
	return body.AwardLevelID, body.ChoiceType, nil
}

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
		"vid":      vid,
		"weekly":   json.RawMessage(data),
		"card":     memberCardView(c.Card),
		"prefs":    s.weeklyClaimPrefs(vid),
		"act_auto": s.actAutoClaimOn(vid),
	})
}

func (s *Server) handleAccountBalance(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.PayBalance(r.Context(), creds)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	var b coinBalance
	if err := json.Unmarshal(data, &b); err != nil {
		writeErr(w, http.StatusBadGateway, fmt.Errorf("书币余额响应解析失败: %w", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vid": vid, "balance": b.Balance, "gift_balance": b.GiftBalance})
}

func (s *Server) handleWeeklyClaim(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	levelID, choiceType, err := decodeWeeklyChoice(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	data, _, err := s.weeklyCall(r.Context(), vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.WeeklyExchange(r.Context(), creds, levelID, choiceType, 1)
	})
	if err != nil {
		writeWeeklyErr(w, err)
		return
	}
	if _, err := s.saveWeeklyClaimPref(vid, levelID, choiceType); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.logf("info", "reading", vid, "保存周奖励领取设置:档位 %d → %s(达成后自动领取)", levelID, weeklyChoiceName(choiceType))
	writeJSON(w, http.StatusOK, map[string]any{"vid": vid, "result": json.RawMessage(data)})
}

func (s *Server) handleWeeklyPref(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	levelID, choiceType, err := decodeWeeklyChoice(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if s.loadAccount(w, vid) == nil {
		return
	}
	prefs, err := s.saveWeeklyClaimPref(vid, levelID, choiceType)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.logf("info", "reading", vid, "保存周奖励领取设置:档位 %d → %s(达成后自动领取)", levelID, weeklyChoiceName(choiceType))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "prefs": prefs})
}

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

func (s *Server) saveWeeklyClaimPref(vid string, level, choice int) (map[string]int, error) {
	prefs := s.weeklyClaimPrefs(vid)
	prefs[strconv.Itoa(level)] = choice
	b, err := json.Marshal(prefs)
	if err != nil {
		return nil, err
	}
	if err := store.SetSetting(s.db, weeklyClaimPrefKey+vid, string(b)); err != nil {
		return nil, err
	}
	// Changing the preference for a level clears any same-week rejection block so the new
	// choice (e.g. switching from rejected book coins to trial card) takes effect immediately.
	s.clearWeeklyBlock(vid, level)
	return prefs, nil
}

func (s *Server) StartWeeklyClaimScheduler(ctx context.Context) {
	s.startPeriodic(ctx, 30*time.Second, 5*time.Minute, s.autoClaimOnce)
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
		callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		data, _, err := s.weeklyCall(callCtx, acc.Vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
			return s.client.WeeklyExchange(callCtx, creds, 0, 0, 0)
		})
		cancel()
		if err != nil {
			continue
		}
		var rw upstream.WeeklyRewards
		if json.Unmarshal(data, &rw) != nil {
			continue
		}
		for _, a := range slices.Concat(rw.ReadtimeAwards, rw.ReaddayAwards, rw.ReadgoalAwards) {
			if a.AwardStatus != upstream.AwardStatusClaimable || s.weeklyBlocked(acc.Vid, a.AwardLevelID) {
				continue
			}
			choice, ok := prefs[strconv.Itoa(a.AwardLevelID)]
			if !ok {
				continue
			}
			claimCtx, claimCancel := context.WithTimeout(ctx, 20*time.Second)
			_, _, err := s.weeklyCall(claimCtx, acc.Vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
				return s.client.WeeklyExchange(claimCtx, creds, a.AwardLevelID, choice, 1)
			})
			claimCancel()
			if err != nil {
				if errors.Is(err, upstream.ErrAwardChoiceRejected) {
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
			if choice == upstream.AwardChoiceBookCoin {
				balCtx, balCancel := context.WithTimeout(ctx, 15*time.Second)
				bal, _, berr := s.weeklyCall(balCtx, acc.Vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
					return s.client.PayBalance(balCtx, creds)
				})
				balCancel()
				var b coinBalance
				if berr == nil && json.Unmarshal(bal, &b) == nil {
					logMsg += fmt.Sprintf(",当前余额 %s(+赠币 %s)", fmtCoin(b.Balance), fmtCoin(b.GiftBalance))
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

func currentWeekKey() string {
	year, week := time.Now().ISOWeek()
	return strconv.Itoa(year) + "-W" + strconv.Itoa(week)
}

func (s *Server) weeklyBlocked(vid string, level int) bool {
	s.weeklyBlockMu.Lock()
	defer s.weeklyBlockMu.Unlock()
	return s.weeklyBlocks[fmt.Sprintf("%s|%d", vid, level)] == currentWeekKey()
}

func (s *Server) markWeeklyBlocked(vid string, level int) {
	s.weeklyBlockMu.Lock()
	if s.weeklyBlocks == nil {
		s.weeklyBlocks = map[string]string{}
	}
	s.weeklyBlocks[fmt.Sprintf("%s|%d", vid, level)] = currentWeekKey()
	s.weeklyBlockMu.Unlock()
}

func (s *Server) clearWeeklyBlock(vid string, level int) {
	s.weeklyBlockMu.Lock()
	delete(s.weeklyBlocks, fmt.Sprintf("%s|%d", vid, level))
	s.weeklyBlockMu.Unlock()
}

func (s *Server) clearWeeklyBlocks(vid string) {
	prefix := vid + "|"
	s.weeklyBlockMu.Lock()
	for k := range s.weeklyBlocks {
		if strings.HasPrefix(k, prefix) {
			delete(s.weeklyBlocks, k)
		}
	}
	s.weeklyBlockMu.Unlock()
}

func fmtCoin(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// withCreds loads credentials for vid, executes op, and retries once after Refresh on ErrSessionExpired.
func withCreds[T any](s *Server, ctx context.Context, vid string, op func(*upstream.Credentials) (T, error)) (T, *store.Credential, error) {
	var zero T
	c, err := store.Load(s.db, vid)
	if err != nil {
		return zero, nil, err
	}
	creds := toUpstream(c)
	out, err := op(creds)
	if errors.Is(err, upstream.ErrSessionExpired) {
		next, rerr := s.client.Refresh(ctx, creds)
		if rerr != nil {
			return zero, nil, fmt.Errorf("会话已过期且续期失败: %w", rerr)
		}
		out, err = op(next)
	}
	if err != nil {
		return zero, nil, err
	}
	return out, c, nil
}

func (s *Server) weeklyCall(ctx context.Context, vid string, op func(*upstream.Credentials) (json.RawMessage, error)) (json.RawMessage, *store.Credential, error) {
	return withCreds(s, ctx, vid, op)
}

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
		if num > 0 && choice == upstream.AwardChoiceCard {
			name = fmt.Sprintf("体验卡 %d 天", num)
		} else if num > 0 {
			name = fmt.Sprintf("书币 %d 个", num)
		}
		state := a.AwardStatusDesc
		switch a.AwardStatus {
		case upstream.AwardStatusClaimed:
			state = "已领取"
		case upstream.AwardStatusClaimable:
			state = "达成,将自动领取"
		default:
			if state == "" {
				state = "未达成"
			}
		}
		lines = append(lines, fmt.Sprintf("· %s → %s,%s", a.AwardLevelDesc, name, state))
	}
	return strings.Join(lines, "\n")
}

type weeklyCardView struct {
	Has       bool  `json:"has"`
	Days      int   `json:"days"`
	RemainSec int64 `json:"remain_seconds"`
	ExpiredAt int64 `json:"expired_at"`
}

func memberCardView(raw string) weeklyCardView {
	var mc struct {
		Expired     int   `json:"expired"`
		ExpiredTime int64 `json:"expiredTime"`
		RemainTime  int64 `json:"remainTime"`
	}
	if raw == "" || json.Unmarshal([]byte(raw), &mc) != nil {
		return weeklyCardView{}
	}
	return weeklyCardView{
		Has: mc.Expired == 0 && mc.RemainTime > 0, Days: int(mc.RemainTime / 86400),
		RemainSec: mc.RemainTime, ExpiredAt: mc.ExpiredTime,
	}
}

func writeWeeklyErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeErr(w, http.StatusBadGateway, err)
}
