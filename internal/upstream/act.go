// Trial-card giveaway campaigns (/act/sendinfinite).
package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type SendInfiniteActivity struct {
	Name            string
	Type            string
	Source          string
	ReceiveWithType bool
}

var SendInfiniteActivities = []SendInfiniteActivity{
	{Name: "热门书单", Type: "hotlist", Source: "hotlist_infinite", ReceiveWithType: true},
	{Name: "飙升榜", Type: "soaring", Source: "soaring", ReceiveWithType: false},
}

type SendInfiniteState struct {
	Day         int `json:"day"`
	Received    int `json:"received"`
	CanReceive  int `json:"canReceive"`
	HadReceived int `json:"hadReceived"`
	SendDays    int `json:"sendDays"`
}

func (s SendInfiniteState) Claimable() bool {
	return (s.Received == 0 && s.Day > 0) || s.CanReceive == 1
}

func (s SendInfiniteState) Days() int {
	if s.Day > 0 {
		return s.Day
	}
	return s.SendDays
}

func (c *Client) sendInfinitePath(act SendInfiniteActivity, cmd string) string {
	q := url.Values{"cmd": {cmd}, "source": {act.Source}, "pf": {weeklyPF}}
	if cmd == "query" || act.ReceiveWithType {
		q.Set("type", act.Type)
		q.Set("guestAllow", "1")
	}
	return "/act/sendinfinite?" + q.Encode()
}

func (c *Client) SendInfiniteQuery(ctx context.Context, creds *Credentials, act SendInfiniteActivity) (SendInfiniteState, error) {
	var state SendInfiniteState
	data, status, err := c.mobileRaw(ctx, creds, http.MethodGet, c.sendInfinitePath(act, "query"), nil, "体验卡活动请求失败")
	if err != nil {
		return state, err
	}
	if status != http.StatusOK {
		return state, fmt.Errorf("体验卡活动请求失败: HTTP %d", status)
	}
	var resp struct {
		errEnvelope
		SendInfiniteState
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return state, fmt.Errorf("体验卡活动响应解析失败: %w", err)
	}
	if err := resp.errEnvelope.check(); err != nil {
		return state, err
	}
	return resp.SendInfiniteState, nil
}

func (c *Client) SendInfiniteReceive(ctx context.Context, creds *Credentials, act SendInfiniteActivity) (json.RawMessage, error) {
	return c.mobileAPI(ctx, creds, http.MethodGet, c.sendInfinitePath(act, "receive"), nil, "体验卡活动请求失败")
}
