package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	loginOverall  = 5 * time.Minute
	pollPerCall   = 65 * time.Second
	pollIdleDelay = time.Second
)

var (
	ErrQRExpired  = errors.New("二维码已过期,请重新扫码")
	ErrQRDeclined = errors.New("授权被拒绝")
)

func (c *Client) Login(ctx context.Context, deviceID string, onQR func(confirmURL string), onStatus func(status string)) (*Credentials, error) {
	ctx, cancel := context.WithTimeout(ctx, loginOverall)
	defer cancel()
	if deviceID == "" {
		deviceID = NewDeviceID()
	}
	ticket, err := c.wxticket(ctx)
	if err != nil {
		return nil, err
	}
	qrUUID, err := c.qrConnect(ctx, ticket)
	if err != nil {
		return nil, err
	}
	if onQR != nil {
		onQR("https://open.weixin.qq.com/connect/confirm?uuid=" + url.QueryEscape(qrUUID))
	}
	wxCode, err := c.pollForCode(ctx, qrUUID, onStatus)
	if err != nil {
		return nil, err
	}
	creds, err := c.exchange(ctx, wxCode, deviceID)
	if err == nil && creds != nil {
		// Re-scanning an existing account starts a fresh credential chain; drop any stale refresh cache.
		c.ForgetAccount(creds.Vid)
	}
	return creds, err
}

type wxTicket struct {
	Signature string
	TimeStamp string
}

func (c *Client) wxticket(ctx context.Context) (*wxTicket, error) {
	body, status, err := c.getJSON(ctx, BaseURL+"/wxticket?nonceStr="+nonceStr, versionHeaders())
	if err != nil {
		return nil, fmt.Errorf("获取 wxticket 失败: %w", err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("获取 wxticket 失败: HTTP %d", status)
	}
	var raw struct {
		Signature string          `json:"signature"`
		TimeStamp json.RawMessage `json:"timeStamp"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("wxticket 响应不是 JSON: %w", err)
	}
	ts := rawString(raw.TimeStamp)
	if raw.Signature == "" || ts == "" {
		return nil, fmt.Errorf("wxticket 响应缺少签名或时间戳")
	}
	return &wxTicket{Signature: raw.Signature, TimeStamp: ts}, nil
}

func (c *Client) qrConnect(ctx context.Context, ticket *wxTicket) (string, error) {
	q := url.Values{
		"appid": {wxAppID}, "noncestr": {nonceStr}, "timestamp": {ticket.TimeStamp},
		"scope": {wxScope}, "signature": {ticket.Signature},
	}
	body, status, err := c.getJSON(ctx, "https://open.weixin.qq.com/connect/sdk/qrconnect?"+q.Encode(), map[string]string{"User-Agent": userAgent})
	if err != nil {
		return "", fmt.Errorf("请求 qrconnect 失败: %w", err)
	}
	var resp struct {
		ErrCode json.Number `json:"errcode"`
		UUID    string      `json:"uuid"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return "", fmt.Errorf("qrconnect 响应不是 JSON: %w", err)
	}
	if status != http.StatusOK || resp.ErrCode.String() != "0" || resp.UUID == "" {
		return "", fmt.Errorf("qrconnect 失败: HTTP %d errcode=%s", status, resp.ErrCode.String())
	}
	return resp.UUID, nil
}

func (c *Client) pollForCode(ctx context.Context, uuid string, onStatus func(string)) (string, error) {
	deadline, hasDeadline := ctx.Deadline()
	if !hasDeadline {
		deadline = time.Now().Add(loginOverall)
	}
	last := -1
	for {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", errors.New("登录超时（5 分钟），请重新生成二维码")
		}
		q := url.Values{"f": {"json"}, "uuid": {uuid}}
		if last >= 0 {
			q.Set("last", fmt.Sprint(last))
		}
		callCtx, cancel := context.WithTimeout(ctx, min(pollPerCall, remaining))
		body, status, err := c.getJSON(callCtx, "https://long.open.weixin.qq.com/connect/l/qrconnect?"+q.Encode(), map[string]string{"User-Agent": "Mozilla/5.0"})
		cancel()
		if err != nil {
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", errors.New("登录超时（5 分钟），请重新生成二维码")
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			if sleepCtx(ctx, pollIdleDelay) != nil {
				return "", ctx.Err()
			}
			continue
		}
		if status != http.StatusOK {
			return "", fmt.Errorf("扫码轮询失败: HTTP %d", status)
		}
		var resp struct {
			WxErrCode int    `json:"wx_errcode"`
			WxCode    string `json:"wx_code"`
		}
		if err := json.Unmarshal(body, &resp); err != nil {
			return "", fmt.Errorf("扫码轮询响应不是 JSON: %w", err)
		}
		switch resp.WxErrCode {
		case 405:
			if resp.WxCode == "" {
				return "", errors.New("扫码已确认但服务端未返回 code")
			}
			return resp.WxCode, nil
		case 404:
			if onStatus != nil && last != 404 {
				onStatus("已扫码,请在手机上确认登录")
			}
			if last == 404 {
				if err := sleepCtx(ctx, pollIdleDelay); err != nil {
					return "", err
				}
			}
		case 402:
			return "", ErrQRExpired
		case 403:
			return "", ErrQRDeclined
		case 408:
			if err := sleepCtx(ctx, pollIdleDelay); err != nil {
				return "", err
			}
		default:
			return "", fmt.Errorf("扫码轮询返回未知状态 %d", resp.WxErrCode)
		}
		last = resp.WxErrCode
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) exchange(ctx context.Context, wxCode, deviceID string) (*Credentials, error) {
	ts := unixMilli()
	random := randIntn(1000)
	creds, err := c.postLogin(ctx, map[string]any{
		"appFirstInstall": 1, "code": wxCode, "deviceId": deviceID, "deviceName": deviceName,
		"installId": newInstallID(), "isAutoLogout": 0, "isFromQrcode": 1, "random": random,
		"signature": sign(ts, deviceID, random), "timestamp": ts, "trackId": "", "deviceType": deviceType,
	})
	if err != nil {
		return nil, err
	}
	creds.DeviceID = deviceID
	return creds, nil
}

type loginResp struct {
	Vid          json.RawMessage `json:"vid"`
	AccessToken  string          `json:"accessToken"`
	RefreshToken string          `json:"refreshToken"`
	ErrCode      json.RawMessage `json:"errCode"`
	ErrMsg       string          `json:"errMsg"`
}

func (c *Client) postLogin(ctx context.Context, payload map[string]any) (*Credentials, error) {
	body, status, err := c.postJSON(ctx, BaseURL+"/login", versionHeaders(), payload)
	if err != nil {
		return nil, fmt.Errorf("请求 /login 失败: %w", err)
	}
	var resp loginResp
	_ = json.Unmarshal(body, &resp)
	if status != http.StatusOK || resp.AccessToken == "" {
		return nil, fmt.Errorf("errCode=%s errMsg=%q (HTTP %d)", strings.TrimSpace(string(resp.ErrCode)), resp.ErrMsg, status)
	}
	creds := &Credentials{
		Vid:          rawString(resp.Vid),
		AccessToken:  resp.AccessToken,
		RefreshToken: resp.RefreshToken,
	}
	if creds.Vid == "" {
		return nil, errors.New("服务端未返回 vid")
	}
	if creds.RefreshToken == "" {
		return nil, errors.New("服务端未返回 refreshToken")
	}
	return creds, nil
}
