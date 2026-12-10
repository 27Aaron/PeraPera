// Web API bridging: exchange mobile credentials for a web session Cookie and call web endpoints.
package upstream

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
)

const (
	webBaseURL   = "https://weread.qq.com"
	webUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var webCookieURL, _ = url.Parse(webBaseURL + "/web/book/read")

// RenewWebCookie renews an existing web session and merges rotated Set-Cookie headers.
func (c *Client) RenewWebCookie(ctx context.Context, cookie string) (string, error) {
	if cookie == "" {
		return "", fmt.Errorf("网页 Cookie 为空")
	}
	body, err := json.Marshal(map[string]any{"rq": "%2Fweb%2Fbook%2Fread", "ql": false})
	if err != nil {
		return "", err
	}
	data, status, cookies, err := c.doRaw(ctx, http.MethodPost, webBaseURL+"/web/login/renewal", map[string]string{
		"User-Agent": webUserAgent,
		"Origin":     webBaseURL,
		"Referer":    webBaseURL + "/",
		"Cookie":     cookie,
	}, body)
	if err != nil {
		return "", fmt.Errorf("续期网页会话失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return "", ErrSessionExpired
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("续期网页会话失败: HTTP %d", status)
	}
	var result struct {
		errEnvelope
		Succ int `json:"succ"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("续期网页会话未成功")
	}
	if err := result.errEnvelope.check(); err != nil {
		return "", err
	}
	if result.Succ != 1 {
		return "", fmt.Errorf("续期网页会话未成功")
	}
	merged := mergeWebCookies(cookie, cookies)
	if !hasCookieValue(merged, "wr_skey") {
		return "", ErrSessionExpired
	}
	return merged, nil
}

func hasCookieValue(cookie, name string) bool {
	req := &http.Request{Header: http.Header{"Cookie": []string{cookie}}}
	ck, err := req.Cookie(name)
	return err == nil && ck.Value != ""
}

func mergeWebCookies(cookie string, updates []*http.Cookie) string {
	// Each merge uses an isolated jar so accounts never share Cookies; normalizing Domain and
	// Path ensures deletion cookies (MaxAge<0 / past Expires) reliably remove existing entries.
	jar, _ := cookiejar.New(nil)
	u := webCookieURL
	if cookie != "" {
		req := &http.Request{Header: http.Header{"Cookie": []string{cookie}}}
		for _, ck := range req.Cookies() {
			ck.Domain = u.Hostname()
			ck.Path = "/"
			jar.SetCookies(u, []*http.Cookie{ck})
		}
	}
	for _, ck := range updates {
		if ck == nil || (ck.Name != "wr_vid" && ck.Name != "wr_skey" && ck.Name != "wr_rt") {
			continue
		}
		if ck.Domain != "" && !strings.EqualFold(strings.TrimPrefix(ck.Domain, "."), u.Hostname()) {
			continue
		}
		cp := *ck
		cp.Domain = u.Hostname()
		cp.Path = "/"
		jar.SetCookies(u, []*http.Cookie{&cp})
	}
	values := make(map[string]string, 3)
	for _, ck := range jar.Cookies(u) {
		if _, ok := values[ck.Name]; !ok {
			values[ck.Name] = ck.Value
		}
	}
	var out []string
	for _, name := range []string{"wr_vid", "wr_skey", "wr_rt"} {
		if v := values[name]; v != "" {
			out = append(out, name+"="+v)
		}
	}
	return strings.Join(out, "; ")
}

// WebCookie exchanges mobile credentials at /web/login/session/init for a web session Cookie.
func (c *Client) WebCookie(ctx context.Context, creds *Credentials) (string, error) {
	if creds == nil || creds.AccessToken == "" || creds.RefreshToken == "" {
		return "", fmt.Errorf("凭据不完整,无法桥接网页会话")
	}
	payload, err := json.Marshal(map[string]any{
		"vid":  creds.Vid,
		"pf":   0,
		"skey": creds.AccessToken,
		"rt":   creds.RefreshToken,
	})
	if err != nil {
		return "", err
	}
	body, status, cookies, err := c.doRaw(ctx, http.MethodPost, webBaseURL+"/web/login/session/init",
		map[string]string{"User-Agent": webUserAgent}, payload)
	if err != nil {
		return "", fmt.Errorf("桥接网页会话失败: %w", err)
	}
	if status == http.StatusUnauthorized {
		return "", ErrSessionExpired
	}
	if status != http.StatusOK {
		return "", fmt.Errorf("桥接网页会话失败: HTTP %d", status)
	}
	env, _ := parseErrEnvelope(body)
	if env.codeString() == "-2012" {
		return "", ErrSessionExpired
	}
	cookie := mergeWebCookies("", cookies)
	if !hasCookieValue(cookie, "wr_skey") {
		return "", fmt.Errorf("桥接网页会话失败: 服务端未下发 wr_skey (HTTP %d errCode=%s errMsg=%q)",
			status, env.codeString(), env.ErrMsg)
	}
	return cookie, nil
}

func (c *Client) WebUserInfo(ctx context.Context, cookie, vid string) (json.RawMessage, error) {
	return c.webGet(ctx, "/web/user", url.Values{"userVid": {vid}}, cookie)
}

func (c *Client) WebMemberCard(ctx context.Context, cookie string) (json.RawMessage, error) {
	return c.webGet(ctx, "/web/pay/memberCardSummary", url.Values{"pf": {"ios"}}, cookie)
}

func (c *Client) webGet(ctx context.Context, path string, query url.Values, cookie string) (json.RawMessage, error) {
	u := webBaseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	data, status, err := c.do(ctx, http.MethodGet, u, map[string]string{"User-Agent": webUserAgent, "cookie": cookie}, nil)
	if err != nil {
		return nil, fmt.Errorf("网页接口 %s 失败: %w", u, err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("网页接口 %s 失败: HTTP %d", u, status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

func (c *Client) webPostJSON(ctx context.Context, path, cookie string, payload any, label string) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	data, status, err := c.do(ctx, http.MethodPost, webBaseURL+path, map[string]string{
		"User-Agent": webUserAgent,
		"cookie":     cookie,
	}, body)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", label, err)
	}
	if status == http.StatusUnauthorized {
		return nil, ErrSessionExpired
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", label, status)
	}
	return data, nil
}
