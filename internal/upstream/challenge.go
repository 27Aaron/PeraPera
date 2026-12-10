// Official reading challenges: progress queries, available challenges, and free challenge enrollment.
package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

const ChallengeLongTermFree = "ChallengeLongTermFree"

var ErrChallengeAlreadyJoined = errors.New("已参与官方挑战赛")

func (c *Client) ChallengeDetail(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	return c.mobileAPI(ctx, creds, http.MethodGet, "/challenge/detail?version=v3", nil, "挑战赛详情请求失败")
}

func (c *Client) ChallengeList(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	return c.mobileAPI(ctx, creds, http.MethodGet, "/challenge/list?version=v3", nil, "挑战赛列表请求失败")
}

func (c *Client) ChallengeHistory(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	return c.mobileAPI(ctx, creds, http.MethodGet, "/challenge/history", nil, "挑战赛历史请求失败")
}

func (c *Client) ChallengeJoin(ctx context.Context, creds *Credentials, challengeID string) (json.RawMessage, error) {
	data, status, err := c.mobileRaw(ctx, creds, http.MethodPost, "/challenge/join", map[string]any{"challengeId": challengeID}, "挑战赛报名请求失败")
	if err != nil {
		return nil, err
	}
	env, _ := parseErrEnvelope(data)
	code := env.codeString()
	// -2904 and -2012 can appear in both 200 and non-200 responses.
	if code == "-2904" {
		return nil, ErrChallengeAlreadyJoined
	}
	if code == "-2012" {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		if code != "" {
			return nil, fmt.Errorf("挑战赛报名请求失败: HTTP %d errcode=%s errmsg=%q", status, code, env.ErrMsg)
		}
		return nil, fmt.Errorf("挑战赛报名请求失败: HTTP %d", status)
	}
	if err := env.check(); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

const (
	ChallengeStatusNone       = 0
	ChallengeStatusInProgress = 1
	ChallengeStatusSucceeded  = 2
	ChallengeStatusFailed     = 3
)

type ChallengeProgress struct {
	ID        string `json:"id"`
	Status    int    `json:"status"`
	StartTime int64  `json:"startTime"`
	EndTime   int64  `json:"endTime"`
	ReadDays  int    `json:"readDays"`
	ReadTime  int    `json:"readTime"`
}

// ParseChallengeDetail extracts the active/most relevant challenge progress from a v3 response.
// Prefers an in-progress challenge if multiple entries exist alongside enrollment placeholders.
func ParseChallengeDetail(data []byte) (ChallengeProgress, bool, error) {
	var resp struct {
		ChallengeList []ChallengeProgress `json:"challengeList"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return ChallengeProgress{}, false, fmt.Errorf("挑战赛详情解析失败: %w", err)
	}
	if len(resp.ChallengeList) == 0 {
		return ChallengeProgress{}, false, nil
	}
	for _, ch := range resp.ChallengeList {
		if ch.Status == ChallengeStatusInProgress {
			return ch, true, nil
		}
	}
	return resp.ChallengeList[0], true, nil
}
