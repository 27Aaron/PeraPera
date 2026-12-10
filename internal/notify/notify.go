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

	// barkIcon is served via jsDelivr CDN (directly reachable from mainland China).
	barkIcon = "https://cdn.jsdelivr.net/gh/27Aaron/PeraPera@main/internal/web/static/bark-icon.png"
)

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

func ValidType(chType string) bool { return len(RequiredParams(chType)) > 0 }

func DefaultParams(chType string) map[string]string {
	if chType == TypeBark {
		return map[string]string{"server": "https://api.day.app"}
	}
	return map[string]string{}
}

var httpClient = func() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = 16
	return &http.Client{
		Timeout:       15 * time.Second,
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}()

func post(ctx context.Context, rawURL, contentType string, body io.Reader, secret string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, body)
	if err != nil {
		return nil, errors.New("推送服务地址无效")
	}
	req.Header.Set("content-type", contentType)
	resp, err := httpClient.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("请求推送服务失败: %s", redact(err.Error(), secret))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<10))
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 16<<10))
		return nil, fmt.Errorf("推送服务返回 HTTP %d %s", resp.StatusCode, redact(strings.TrimSpace(string(detail)), secret))
	}
	return io.ReadAll(io.LimitReader(resp.Body, 64<<10))
}

func postJSON(ctx context.Context, rawURL string, payload any, secret string) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return post(ctx, rawURL, "application/json; charset=UTF-8", bytes.NewReader(body), secret)
}

func redact(msg, secret string) string {
	if secret == "" {
		return msg
	}
	msg = strings.ReplaceAll(msg, secret, "[REDACTED]")
	if escaped := url.PathEscape(secret); escaped != secret {
		msg = strings.ReplaceAll(msg, escaped, "[REDACTED]")
	}
	return msg
}

func checkCode(data []byte, wantCode int, provider, secret string) error {
	var resp struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
	}
	if err := json.Unmarshal(data, &resp); err != nil {
		return errors.New("推送服务响应格式无效")
	}
	if resp.Code != wantCode {
		msg := resp.Message
		if msg == "" {
			msg = resp.Msg
		}
		return fmt.Errorf("%s 返回错误: %s", provider, redact(msg, secret))
	}
	return nil
}

// Send pushes one message to the given channel.
func Send(ctx context.Context, chType string, params map[string]string, title, body string) error {
	switch chType {
	case TypeBark:
		key := strings.TrimSpace(params["device_key"])
		if key == "" {
			return errors.New("缺少 device_key")
		}
		server := strings.TrimRight(strings.TrimSpace(params["server"]), "/")
		if server == "" {
			server = "https://api.day.app"
		}
		data, err := postJSON(ctx, server+"/"+url.PathEscape(key), map[string]string{
			"title": title, "body": body, "group": "perapera", "icon": barkIcon,
		}, key)
		if err != nil {
			return err
		}
		return checkCode(data, 200, "bark", key)

	case TypeTelegram:
		token, chatID := strings.TrimSpace(params["bot_token"]), strings.TrimSpace(params["chat_id"])
		if token == "" || chatID == "" {
			return errors.New("缺少 bot_token 或 chat_id")
		}
		data, err := postJSON(ctx, "https://api.telegram.org/bot"+url.PathEscape(token)+"/sendMessage", map[string]string{
			"chat_id": chatID, "text": title + "\n" + body,
		}, token)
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
			return fmt.Errorf("telegram 返回错误: %s", redact(resp.Description, token))
		}
		return nil

	case TypeServerChan:
		key := strings.TrimSpace(params["send_key"])
		if key == "" {
			return errors.New("缺少 send_key")
		}
		form := url.Values{"title": {title}, "desp": {body}}
		data, err := post(ctx, "https://sctapi.ftqq.com/"+url.PathEscape(key)+".send",
			"application/x-www-form-urlencoded", strings.NewReader(form.Encode()), key)
		if err != nil {
			return err
		}
		return checkCode(data, 0, "serverchan", key)

	case TypePushPlus:
		token := strings.TrimSpace(params["token"])
		if token == "" {
			return errors.New("缺少 token")
		}
		data, err := postJSON(ctx, "https://www.pushplus.plus/send", map[string]string{
			"token": token, "title": title, "content": body, "template": "txt",
		}, token)
		if err != nil {
			return err
		}
		return checkCode(data, 200, "pushplus", token)
	}
	return fmt.Errorf("未知推送类型 %q", chType)
}
