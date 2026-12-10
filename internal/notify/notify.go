// Package notify implements delivery for push channels: Bark, Telegram, ServerChan, and pushplus.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	TypeBark       = "bark"
	TypeTelegram   = "telegram"
	TypeServerChan = "serverchan"
	TypePushPlus   = "pushplus"
)

// RequiredParams returns the required parameter names for a channel, used for validation
// before saving.
func RequiredParams(chType string) []string {
	switch chType {
	case TypeBark:
		return []string{"device_key"}
	case TypeTelegram:
		return []string{"bot_token", "chat_id"}
	case TypeServerChan:
		return []string{"send_key"}
	case TypePushPlus:
		return []string{"token"}
	}
	return nil
}

// ValidType reports whether a channel type is supported.
func ValidType(chType string) bool {
	return len(RequiredParams(chType)) > 0
}

// DefaultParams returns default parameter values (the self-hosted server address for Bark);
// other channels have no defaults.
func DefaultParams(chType string) map[string]string {
	if chType == TypeBark {
		return map[string]string{"server": "https://api.day.app"}
	}
	return map[string]string{}
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

// do checks the status code. The Bark/Telegram/ServerChan keys live in the URL path, and
// *url.Error embeds the full URL in its message, so strip the URL to keep keys out of logs.
func do(req *http.Request) ([]byte, error) {
	resp, err := httpClient.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("请求推送服务失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// A non-2xx body usually carries the concrete reason (invalid key, quota exceeded);
		// include up to 2 KB in the error to aid troubleshooting. Draining the body also lets
		// the connection be reused.
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
		return nil, fmt.Errorf("推送服务返回 HTTP %d %s", resp.StatusCode, strings.TrimSpace(string(detail)))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}

func postJSON(ctx context.Context, rawURL string, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("推送服务地址无效")
	}
	req.Header.Set("content-type", "application/json; charset=UTF-8")
	return do(req)
}

func postForm(ctx context.Context, rawURL string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, errors.New("推送服务地址无效")
	}
	req.Header.Set("content-type", "application/x-www-form-urlencoded")
	return do(req)
}

// Send pushes one message to the given channel.
func Send(ctx context.Context, chType string, params map[string]string, title, body string) error {
	switch chType {
	case TypeBark:
		return sendBark(ctx, params, title, body)
	case TypeTelegram:
		return sendTelegram(ctx, params, title, body)
	case TypeServerChan:
		return sendServerChan(ctx, params, title, body)
	case TypePushPlus:
		return sendPushPlus(ctx, params, title, body)
	}
	return fmt.Errorf("未知推送类型 %q", chType)
}

// barkIcon is the icon shown in Bark pushes: the repository favicon served through the
// jsdelivr CDN, which is directly reachable from mainland China.
const barkIcon = "https://cdn.jsdelivr.net/gh/27Aaron/PeraPera@main/internal/web/static/favicon.png"

// Bark: POST {server}/{device_key}; the server parameter overrides the self-hosted endpoint.
func sendBark(ctx context.Context, p map[string]string, title, body string) error {
	key := strings.TrimSpace(p["device_key"])
	if key == "" {
		return errors.New("缺少 device_key")
	}
	server := strings.TrimRight(strings.TrimSpace(p["server"]), "/")
	if server == "" {
		server = "https://api.day.app"
	}
	data, err := postJSON(ctx, server+"/"+url.PathEscape(key), map[string]string{
		"title": title,
		"body":  body,
		"group": "perapera",
		"icon":  barkIcon,
	})
	if err != nil {
		return err
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return errors.New("推送服务响应格式无效")
	}
	if resp.Code != 200 {
		return fmt.Errorf("bark 返回错误: %s", resp.Message)
	}
	return nil
}

// Telegram: Bot API sendMessage.
func sendTelegram(ctx context.Context, p map[string]string, title, body string) error {
	token := strings.TrimSpace(p["bot_token"])
	chatID := strings.TrimSpace(p["chat_id"])
	if token == "" || chatID == "" {
		return errors.New("缺少 bot_token 或 chat_id")
	}
	rawURL := "https://api.telegram.org/bot" + token + "/sendMessage"
	data, err := postJSON(ctx, rawURL, map[string]string{
		"chat_id": chatID,
		"text":    title + "\n" + body,
	})
	if err != nil {
		return err
	}
	var resp struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return errors.New("推送服务响应格式无效")
	}
	if !resp.OK {
		return fmt.Errorf("telegram 返回错误: %s", resp.Description)
	}
	return nil
}

// ServerChan Turbo: POST {sendkey}.send; messages are delivered through the service's account.
func sendServerChan(ctx context.Context, p map[string]string, title, body string) error {
	key := strings.TrimSpace(p["send_key"])
	if key == "" {
		return errors.New("缺少 send_key")
	}
	form := url.Values{}
	form.Set("title", title)
	form.Set("desp", body)
	data, err := postForm(ctx, "https://sctapi.ftqq.com/"+url.PathEscape(key)+".send", form)
	if err != nil {
		return err
	}
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return errors.New("推送服务响应格式无效")
	}
	if resp.Code != 0 {
		return fmt.Errorf("serverchan 返回错误: %s", resp.Message)
	}
	return nil
}

// pushplus: POST /send; the txt template prevents content from being treated as HTML.
func sendPushPlus(ctx context.Context, p map[string]string, title, body string) error {
	token := strings.TrimSpace(p["token"])
	if token == "" {
		return errors.New("缺少 token")
	}
	data, err := postJSON(ctx, "https://www.pushplus.plus/send", map[string]string{
		"token":    token,
		"title":    title,
		"content":  body,
		"template": "txt",
	})
	if err != nil {
		return err
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return errors.New("推送服务响应格式无效")
	}
	if resp.Code != 200 {
		return fmt.Errorf("pushplus 返回错误: %s", resp.Msg)
	}
	return nil
}
