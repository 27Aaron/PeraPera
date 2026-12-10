// Trial-card activities: the service occasionally gifts trial-card days through
// /act/sendinfinite (e.g. hot lists and soaring charts). Query and claim share
// one endpoint and are distinguished by cmd; each activity takes a different
// parameter combination, as listed in the activity registry.
package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// SendInfiniteActivity describes a trial-card giveaway activity and its
// query/claim parameter combination.
type SendInfiniteActivity struct {
	Name   string // display name (used in logs and notifications)
	Type   string // type parameter (always required for queries)
	Source string // source parameter; uniquely identifies the activity
	// Whether claiming also sends type/guestAllow: hot lists need it (missing
	// type yields -2003), soaring does not.
	ReceiveWithType bool
}

// SendInfiniteActivities lists the known card-giveaway activities.
var SendInfiniteActivities = []SendInfiniteActivity{
	{Name: "热门书单", Type: "hotlist", Source: "hotlist_infinite", ReceiveWithType: true},
	{Name: "飙升榜", Type: "soaring", Source: "soaring", ReceiveWithType: false},
}

// SendInfiniteState covers the response fields of both activities: hotlist uses
// received/day, soaring uses canReceive/hadReceived/sendDays.
type SendInfiniteState struct {
	Day         int `json:"day"`
	Received    int `json:"received"`
	CanReceive  int `json:"canReceive"`
	HadReceived int `json:"hadReceived"`
	SendDays    int `json:"sendDays"`
}

// Claimable reports whether a reward can currently be claimed.
func (s SendInfiniteState) Claimable() bool {
	if s.Received == 0 && s.Day > 0 {
		return true
	}
	return s.CanReceive == 1
}

// Days returns the number of days gifted by this activity.
func (s SendInfiniteState) Days() int {
	if s.Day > 0 {
		return s.Day
	}
	return s.SendDays
}

// sendInfinite calls /act/sendinfinite; cmd=query queries and receive claims.
// An expired session returns ErrSessionExpired so callers can refresh and retry.
func (c *Client) sendInfinite(ctx context.Context, creds *Credentials, act SendInfiniteActivity, cmd string) (json.RawMessage, error) {
	q := url.Values{}
	q.Set("cmd", cmd)
	q.Set("source", act.Source)
	q.Set("pf", weeklyPF)
	if cmd == "query" || act.ReceiveWithType {
		q.Set("type", act.Type)
		q.Set("guestAllow", "1")
	}
	headers := versionHeaders()
	for k, v := range authHeaders(creds) {
		headers[k] = v
	}
	data, status, err := c.getJSON(ctx, BaseURL+"/act/sendinfinite?"+q.Encode(), headers)
	if err != nil {
		return nil, fmt.Errorf("体验卡活动请求失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("体验卡活动请求失败: HTTP %d", status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// SendInfiniteQuery queries activity state (whether already claimed, claimable days).
func (c *Client) SendInfiniteQuery(ctx context.Context, creds *Credentials, act SendInfiniteActivity) (SendInfiniteState, error) {
	var state SendInfiniteState
	data, err := c.sendInfinite(ctx, creds, act, "query")
	if err != nil {
		return state, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return state, fmt.Errorf("体验卡活动响应解析失败: %w", err)
	}
	return state, nil
}

// SendInfiniteReceive claims the trial-card days gifted by an activity. When
// nothing is claimable the server returns a business error (e.g. -2038), which
// callers should treat as "nothing to claim".
func (c *Client) SendInfiniteReceive(ctx context.Context, creds *Credentials, act SendInfiniteActivity) (json.RawMessage, error) {
	return c.sendInfinite(ctx, creds, act, "receive")
}
