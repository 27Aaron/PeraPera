// Weekly reading rewards: reading time/days convert to points that can be
// redeemed for trial-card days or book coins. The weekly/exchange endpoint
// serves both queries and claims, distinguished by the isExchangeAward parameter.
package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// weeklyPF is the platform identifier for reward endpoints, matching the server's example.
const weeklyPF = "weread_wx-2001-iap-2001-iphone"

// Reward tier status.
const (
	AwardStatusLocked    = 0 // not achieved
	AwardStatusClaimable = 1 // claimable
	AwardStatusClaimed   = 2 // claimed
)

// Reward choice types (awardChoices[].choiceType and awardChooseType when claiming).
const (
	AwardChoiceCard     = 1 // trial-card days
	AwardChoiceBookCoin = 2 // book coins
)

// WeeklyAwardChoice is one selectable reward under a tier.
type WeeklyAwardChoice struct {
	ChoiceType int `json:"choiceType"` // 1=trial-card days, 2=book coins
	AwardNum   int `json:"awardNum"`   // amount: number of days or book coins
	CanChoice  int `json:"canChoice"`
}

// WeeklyAward is one weekly reward tier.
type WeeklyAward struct {
	AwardLevelID     int                 `json:"awardLevelId"`
	AwardChooseType  int                 `json:"awardChooseType"` // reward type chosen at claim time, recorded once claimed
	AwardStatus      int                 `json:"awardStatus"`
	AwardStatusDesc  string              `json:"awardStatusDesc"`  // claim / claimed / 120 minutes short / 1 day short
	AwardLevelDesc   string              `json:"awardLevelDesc"`   // read 30 minutes / read 2 days
	AwardChoicesDesc string              `json:"awardChoicesDesc"` // 1 trial-card day or 1 book coin (the server's own text says "infinite card")
	AwardChoices     []WeeklyAwardChoice `json:"awardChoices"`
}

// WeeklyPeriodDetail is per-day reading seconds (7 entries for this week, 30 for this month).
type WeeklyPeriodDetail struct {
	ReadDays  []int `json:"readDays"`
	ReadTimes int   `json:"readTimes"`
}

// WeeklyRewards is the response of the weekly/exchange query mode (the fields
// the frontend needs).
type WeeklyRewards struct {
	ReadingTime       int           `json:"readingTime"` // reading seconds this week
	ReadingDay        int           `json:"readingDay"`  // reading days this week
	IsMCardVip        int           `json:"isMCardVip"`
	ValidDayMinSecond int           `json:"validDayMinSecond"`
	ReadtimeAwards    []WeeklyAward `json:"readtimeAwards"`
	ReaddayAwards     []WeeklyAward `json:"readdayAwards"`
	ReadgoalAwards    []WeeklyAward `json:"readgoalAwards"`
	InfiniteCard      struct {
		Day      int    `json:"day"`
		Paying   int    `json:"paying"`
		ItemID   string `json:"itemId"`
		CardType string `json:"cardType"`
	} `json:"infiniteCard"`
	WeekReadDaysDetail   WeeklyPeriodDetail `json:"weekReadDaysDetail"`
	MonthReadDaysDetail  WeeklyPeriodDetail `json:"monthReadDaysDetail"`
	ReadTimeGears        []int              `json:"readTimeGears"`
	RewardRules          []string           `json:"rewardRules"`
	AwardStatusOuterDesc string             `json:"awardStatusOuterDesc"`
}

// ErrAwardChoiceRejected means the server rejected the reward type chosen for
// this tier (errcode -2417). Since late October 2026 the service has blocked
// book-coin claims on the "read 7 days" tier for regular accounts in e-ink and
// other non-phone sessions (issue #102): the menu omits the option and
// submitting outside the menu is rejected too, independent of channel. After
// receiving this error, callers should not retry the same tier within the same
// claim window.
var ErrAwardChoiceRejected = errors.New("服务端拒绝了该档位的奖品选择")

// ParseWeeklyRewards parses the raw response of the query mode.
func ParseWeeklyRewards(data json.RawMessage) (*WeeklyRewards, error) {
	var rw WeeklyRewards
	if err := json.Unmarshal(data, &rw); err != nil {
		return nil, fmt.Errorf("周阅读奖励响应解析失败: %w", err)
	}
	return &rw, nil
}

// TodayReadSeconds returns today's reading seconds from a weekly rewards query.
// weekReadDaysDetail.readDays holds this week's per-day reading seconds,
// Monday through Sunday, 7 entries, sourced from and ordered like the weekly bar
// chart on the "My Reading" page; when the server occasionally sends more than
// 7 entries, the last 7 are used, matching the frontend's slice(-7) behavior.
// If the detail is missing or today's position cannot be determined, ok=false
// and callers should apply their own "cannot determine" fallback.
func (rw *WeeklyRewards) TodayReadSeconds(now time.Time) (int, bool) {
	days := rw.WeekReadDaysDetail.ReadDays
	if len(days) == 0 {
		return 0, false
	}
	if len(days) > 7 {
		days = days[len(days)-7:]
	}
	idx := (int(now.Weekday()) + 6) % 7 // 0=Monday
	if idx >= len(days) {
		return 0, false
	}
	return days[idx], true
}

// WeeklyExchange queries or claims weekly reading rewards.
// isExchangeAward=0 queries (all other parameters set to 0); =1 claims, with
// awardLevelID and awardChooseType selecting the tier and reward type
// (1=trial-card days, 2=book coins).
// Note: the claim parameter is named awardChoiceType, inconsistent with
// awardChooseType in responses; using the latter is rejected by the server with
// errcode -2417 (observed live). pf is required; omitting it reports -2003.
// Returns raw JSON; an expired session returns ErrSessionExpired so callers can
// refresh and retry.
func (c *Client) WeeklyExchange(ctx context.Context, creds *Credentials, awardLevelID, awardChooseType, isExchangeAward int) (json.RawMessage, error) {
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	payload := map[string]any{
		"awardLevelId":    awardLevelID,
		"awardChoiceType": awardChooseType,
		"isExchangeAward": isExchangeAward,
		"pf":              weeklyPF,
	}
	data, status, err := c.postJSON(ctx, BaseURL+"/weekly/exchange", headers, payload)
	if err != nil {
		return nil, fmt.Errorf("周阅读奖励请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		// Non-200 response bodies usually carry errcode/errmsg (e.g. -2417/-2003);
		// include them to aid diagnosis.
		var env struct {
			ErrCode json.Number `json:"errcode"`
			ErrMsg  string      `json:"errmsg"`
		}
		if json.Unmarshal(data, &env) == nil && env.ErrCode.String() != "" {
			// -2417 = the tier does not accept the chosen reward type; type it
			// separately so the scheduler suppresses retries.
			if env.ErrCode.String() == "-2417" {
				return nil, fmt.Errorf("%w: HTTP %d errcode=%s", ErrAwardChoiceRejected, status, env.ErrCode.String())
			}
			return nil, fmt.Errorf("周阅读奖励请求失败: HTTP %d errcode=%s errmsg=%q", status, env.ErrCode.String(), env.ErrMsg)
		}
		return nil, fmt.Errorf("周阅读奖励请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}
