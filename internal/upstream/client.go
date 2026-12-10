// Package upstream implements the service's private mobile (e-ink client)
// protocol: QR-code login, credential refresh, reading heartbeats, and rewards.
package upstream

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	BaseURL = "https://i.weread.qq.com"

	wxAppID  = "wxab9b71ad2b90ff34"
	wxScope  = "snsapi_userinfo,snsapi_timeline,snsapi_friend"
	nonceStr = "weread"

	deviceName = "BOOX"
	deviceType = 3

	// Complete device fingerprint of the 2.1.2 Android client on an Onyx BOOX e-ink device.
	userAgent  = "WeRead/2.1.2 WRBrand/Onyx wr_eink Dalvik/2.1.0 (Linux; U; Android 11; BOOX Build/onyx)"
	appVersion = "2.1.2.10245900"

	maxResponseBytes = 16 << 20
)

// Credentials is the four-part credential set persisted in SQLite.
type Credentials struct {
	Vid          string
	AccessToken  string
	RefreshToken string
	DeviceID     string
}

// Client is a protocol client; a custom *http.Client can be injected for testing.
type Client struct {
	HTTP *http.Client
	// OnRefresh is called synchronously after each successful refresh before waiting callers return.
	OnRefresh func(next *Credentials)

	refreshMu sync.Mutex
	refreshes map[string]*refreshState
	refreshWG sync.WaitGroup
}

type refreshCall struct {
	source Credentials
	done   chan struct{}
	next   *Credentials
	err    error
}

// refreshState tracks single-flight refreshes and every generation previously consumed for one vid.
type refreshState struct {
	inFlight *refreshCall
	latest   *Credentials
	consumed map[Credentials]struct{}
}

func NewClient() *Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.MaxIdleConnsPerHost = 16
	return &Client{
		HTTP: &http.Client{
			Timeout:       70 * time.Second,
			Transport:     tr,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		refreshes: make(map[string]*refreshState),
	}
}

// ForgetAccount evicts cached refresh state for a deleted or freshly re-logged-in account.
func (c *Client) ForgetAccount(vid string) {
	c.refreshMu.Lock()
	delete(c.refreshes, vid)
	c.refreshMu.Unlock()
}

// WaitRefreshes blocks until all in-flight WithoutCancel credential refreshes finish persisting.
func (c *Client) WaitRefreshes() { c.refreshWG.Wait() }

func versionHeaders() map[string]string {
	return map[string]string{
		"baseapi":    "30",
		"appver":     appVersion,
		"basever":    appVersion,
		"osver":      "11",
		"channelId":  "900",
		"User-Agent": userAgent,
	}
}

func authedHeaders(creds *Credentials) map[string]string {
	h := versionHeaders()
	h["vid"] = creds.Vid
	h["accessToken"] = creds.AccessToken
	return h
}

// errEnvelope parses both camelCase (errCode/errMsg) and lowercase (errcode/errmsg) envelopes
// in a single pass, leveraging Go's case-insensitive JSON field matching.
type errEnvelope struct {
	ErrCode json.RawMessage `json:"errcode"`
	ErrMsg  string          `json:"errmsg"`
}

func (e errEnvelope) codeString() string { return rawString(e.ErrCode) }

func (e errEnvelope) check() error {
	code := e.codeString()
	if code == "" || code == "0" {
		return nil
	}
	if code == "-2012" {
		return ErrSessionExpired
	}
	return fmt.Errorf("errCode=%s errMsg=%q", code, e.ErrMsg)
}

func parseErrEnvelope(body []byte) (errEnvelope, bool) {
	var env errEnvelope
	if json.Unmarshal(body, &env) != nil {
		return errEnvelope{}, false
	}
	return env, true
}

func checkBusinessCode(body []byte) error {
	env, ok := parseErrEnvelope(body)
	if !ok {
		return nil
	}
	return env.check()
}

// ErrSessionExpired indicates the server considers the session invalid (-2012 / HTTP 401).
var ErrSessionExpired = errors.New("会话已过期")

func sign(timestampMs int64, deviceID string, random int) string {
	var buf [64]byte
	b := strconv.AppendInt(buf[:0], timestampMs, 10)
	b = append(b, deviceID...)
	b = strconv.AppendInt(b, int64(random), 10)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (c *Client) doRaw(ctx context.Context, method, rawURL string, headers map[string]string, body []byte) ([]byte, int, []*http.Cookie, error) {
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, r)
	if err != nil {
		return nil, 0, nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("content-type", "application/json; charset=UTF-8")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	return data, resp.StatusCode, resp.Cookies(), err
}

func (c *Client) do(ctx context.Context, method, rawURL string, headers map[string]string, body []byte) ([]byte, int, error) {
	data, status, _, err := c.doRaw(ctx, method, rawURL, headers, body)
	return data, status, err
}

func (c *Client) getJSON(ctx context.Context, rawURL string, headers map[string]string) ([]byte, int, error) {
	return c.do(ctx, http.MethodGet, rawURL, headers, nil)
}

func (c *Client) postJSON(ctx context.Context, rawURL string, headers map[string]string, payload any) ([]byte, int, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, 0, err
	}
	return c.do(ctx, http.MethodPost, rawURL, headers, body)
}

// mobileRaw performs an authenticated mobile API request, validating non-nil credentials and HTTP 401.
func (c *Client) mobileRaw(ctx context.Context, creds *Credentials, method, path string, payload any, label string) ([]byte, int, error) {
	if creds == nil {
		return nil, 0, fmt.Errorf("凭据不完整,%s", label)
	}
	var (
		data   []byte
		status int
		err    error
	)
	if method == http.MethodGet {
		data, status, err = c.getJSON(ctx, BaseURL+path, authedHeaders(creds))
	} else {
		data, status, err = c.postJSON(ctx, BaseURL+path, authedHeaders(creds), payload)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("%s: %w", label, err)
	}
	if status == http.StatusUnauthorized {
		return nil, status, ErrSessionExpired
	}
	return data, status, nil
}

// mobileAPI executes an authenticated mobile API request and validates HTTP 200 + business errCode.
func (c *Client) mobileAPI(ctx context.Context, creds *Credentials, method, path string, payload any, label string) (json.RawMessage, error) {
	data, status, err := c.mobileRaw(ctx, creds, method, path, payload, label)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("%s: HTTP %d", label, status)
	}
	if err := checkBusinessCode(data); err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// rawString extracts a string from a JSON field that may be a string, number, or null.
func rawString(raw json.RawMessage) string {
	s := string(bytes.TrimSpace(raw))
	if s == "" || s == "null" {
		return ""
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var unquoted string
		if json.Unmarshal(raw, &unquoted) == nil {
			return unquoted
		}
	}
	return s
}

func randIntn(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		panic("upstream: crypto/rand unavailable: " + err.Error())
	}
	return int(v.Int64())
}

func randomDigits(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		panic("upstream: crypto/rand unavailable: " + err.Error())
	}
	for i, b := range buf {
		buf[i] = '0' + b%10
	}
	return string(buf)
}

// NewDeviceID generates an e-ink device ID: eink334691225 + 19-digit zero-padded 63-bit random int.
func NewDeviceID() string {
	v, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 63))
	if err != nil {
		panic("upstream: crypto/rand unavailable: " + err.Error())
	}
	return fmt.Sprintf("eink334691225%019d", v.Int64())
}

func newInstallID() string { return "eink31" + randomDigits(26) }

func unixMilli() int64 { return time.Now().UnixMilli() }
