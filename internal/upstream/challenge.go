// Official reading challenges: progress queries, available challenges, and free
// challenge enrollment. challengeId is a string; free challenges (e.g. the
// 21-day one) are not in the list, so enrollment calls join directly with a
// fixed ID.
package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// ChallengeLongTermFree is the fixed challengeId of the long-running free 21-day
// reading challenge: accumulating targetTime (10 hours) of reading within 21
// days completes it, and the server automatically grants the badge and rewards.
const ChallengeLongTermFree = "ChallengeLongTermFree"

// ErrChallengeAlreadyJoined indicates the account is already in a challenge
// (join returns errcode -2904).
var ErrChallengeAlreadyJoined = errors.New("已参与官方挑战赛")

// ChallengeDetail queries the current progress of an official reading challenge
// (the one enrolled). version=v3 returns a challengeList array, empty when not
// enrolled; the earlier scene=1 was actually a check-in endpoint that always
// returned an empty shell and is deprecated. An expired session returns
// ErrSessionExpired so callers can refresh and retry.
func (c *Client) ChallengeDetail(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	data, status, err := c.getJSON(ctx, BaseURL+"/challenge/detail?version=v3", headers)
	if err != nil {
		return nil, fmt.Errorf("挑战赛详情请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("挑战赛详情请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// ChallengeList lists the official challenges available to join.
// An expired session returns ErrSessionExpired so callers can refresh and retry.
func (c *Client) ChallengeList(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	data, status, err := c.getJSON(ctx, BaseURL+"/challenge/list?version=v3", headers)
	if err != nil {
		return nil, fmt.Errorf("挑战赛列表请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("挑战赛列表请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// ChallengeHistory queries past challenge results (each run's start/end time,
// outcome, and site-wide data). An expired session returns ErrSessionExpired so
// callers can refresh and retry.
func (c *Client) ChallengeHistory(ctx context.Context, creds *Credentials) (json.RawMessage, error) {
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	data, status, err := c.getJSON(ctx, BaseURL+"/challenge/history", headers)
	if err != nil {
		return nil, fmt.Errorf("挑战赛历史请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("挑战赛历史请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// ChallengeJoin enrolls in an official challenge. Only free challenges can use
// this endpoint; paid challenges (e.g. readchallenge4/5) require in-app payment,
// and the server rejects enrollment by challengeId alone with -2003. Returns
// ErrChallengeAlreadyJoined when already in a challenge and ErrSessionExpired
// when the session has expired.
// Note: the error envelope uses errcode/errmsg (lowercase), unlike errCode in
// weekly/exchange; Go's JSON unmarshaling is case-insensitive, so lowercase tags
// cover both spellings.
func (c *Client) ChallengeJoin(ctx context.Context, creds *Credentials, challengeID string) (json.RawMessage, error) {
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	payload := map[string]any{"challengeId": challengeID}
	data, status, err := c.postJSON(ctx, BaseURL+"/challenge/join", headers, payload)
	if err != nil {
		return nil, fmt.Errorf("挑战赛报名请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	// -2904 (already joined) can appear in both 200 and non-200 responses, so
	// check it before the status code.
	if code, _ := joinErrcode(data); code == "-2904" {
		return nil, ErrChallengeAlreadyJoined
	}
	if status != http.StatusOK {
		if code, msg := joinErrcode(data); code != "" {
			return nil, fmt.Errorf("挑战赛报名请求失败: HTTP %d errcode=%s errmsg=%q", status, code, msg)
		}
		return nil, fmt.Errorf("挑战赛报名请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// joinErrcode parses join's error envelope; code is empty when errcode is absent.
func joinErrcode(data []byte) (code, msg string) {
	var env struct {
		ErrCode json.Number `json:"errcode"`
		ErrMsg  string      `json:"errmsg"`
	}
	if json.Unmarshal(data, &env) != nil {
		return "", ""
	}
	return env.ErrCode.String(), env.ErrMsg
}

// Challenge status enum (the status field in the detail response, matching the
// app's ChallengeStatus).
const (
	ChallengeStatusNone       = 0 // not enrolled
	ChallengeStatusInProgress = 1 // in progress
	ChallengeStatusSucceeded  = 2 // completed
	ChallengeStatusFailed     = 3 // failed/ended
)

// ChallengeProgress is a summary of the current challenge from the detail
// response, used by the scheduler to decide when to enroll and notify; the UI
// still renders the raw JSON rather than this struct.
type ChallengeProgress struct {
	ID        string `json:"id"`
	Status    int    `json:"status"`
	StartTime int64  `json:"startTime"`
	EndTime   int64  `json:"endTime"`
	ReadDays  int    `json:"readDays"`
	ReadTime  int    `json:"readTime"`
}

// ParseChallengeDetail extracts the current challenge progress from a
// detail (version=v3) response; ok=false means no challenge is enrolled
// (challengeList is empty).
func ParseChallengeDetail(data []byte) (p ChallengeProgress, ok bool, err error) {
	var resp struct {
		ChallengeList []ChallengeProgress `json:"challengeList"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return ChallengeProgress{}, false, fmt.Errorf("挑战赛详情解析失败: %w", err)
	}
	if len(resp.ChallengeList) == 0 {
		return ChallengeProgress{}, false, nil
	}
	return resp.ChallengeList[0], true, nil
}
