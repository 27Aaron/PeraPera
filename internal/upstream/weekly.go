// Weekly reading rewards (/weekly/exchange).
package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const weeklyPF = "weread_wx-2001-iap-2001-iphone"

const (
	AwardStatusLocked    = 0
	AwardStatusClaimable = 1
	AwardStatusClaimed   = 2
)

const (
	AwardChoiceCard     = 1
	AwardChoiceBookCoin = 2
)

type WeeklyAwardChoice struct {
	ChoiceType int `json:"choiceType"`
	AwardNum   int `json:"awardNum"`
	CanChoice  int `json:"canChoice"`
}

type WeeklyAward struct {
	AwardLevelID     int                 `json:"awardLevelId"`
	AwardChooseType  int                 `json:"awardChooseType"`
	AwardStatus      int                 `json:"awardStatus"`
	AwardStatusDesc  string              `json:"awardStatusDesc"`
	AwardLevelDesc   string              `json:"awardLevelDesc"`
	AwardChoicesDesc string              `json:"awardChoicesDesc"`
	AwardChoices     []WeeklyAwardChoice `json:"awardChoices"`
}

type WeeklyPeriodDetail struct {
	ReadDays  []int `json:"readDays"`
	ReadTimes int   `json:"readTimes"`
}

type WeeklyRewards struct {
	ReadingTime       int           `json:"readingTime"`
	ReadingDay        int           `json:"readingDay"`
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

var ErrAwardChoiceRejected = errors.New("服务端拒绝了该档位的奖品选择")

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

// WeeklyExchange queries (isExchangeAward=0) or claims (isExchangeAward=1) weekly reading rewards.
func (c *Client) WeeklyExchange(ctx context.Context, creds *Credentials, awardLevelID, awardChooseType, isExchangeAward int) (json.RawMessage, error) {
	data, status, err := c.mobileRaw(ctx, creds, http.MethodPost, "/weekly/exchange", map[string]any{
		"awardLevelId":    awardLevelID,
		"awardChoiceType": awardChooseType,
		"isExchangeAward": isExchangeAward,
		"pf":              weeklyPF,
	}, "周阅读奖励请求失败")
	if err != nil {
		return nil, err
	}
	env, _ := parseErrEnvelope(data)
	code := env.codeString()
	// Check -2417 and -2012 on both 200 and non-200 HTTP responses.
	if code == "-2417" {
		return nil, fmt.Errorf("%w: HTTP %d errcode=%s", ErrAwardChoiceRejected, status, code)
	}
	if code == "-2012" {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		if code != "" {
			return nil, fmt.Errorf("周阅读奖励请求失败: HTTP %d errcode=%s errmsg=%q", status, code, env.ErrMsg)
		}
		return nil, fmt.Errorf("周阅读奖励请求失败: HTTP %d", status)
	}
	if err := env.check(); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}
