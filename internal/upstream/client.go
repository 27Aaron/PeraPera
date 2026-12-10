// Package upstream implements the service's private mobile (e-ink client)
// protocol: QR-code login from a terminal and refreshToken renewal.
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
	"sync"
	"time"
)

const (
	BaseURL = "https://i.weread.qq.com"

	// AppID and OAuth scope registered for the service; QR-code
	// authorization uses exactly these parameters.
	wxAppID  = "wxab9b71ad2b90ff34"
	wxScope  = "snsapi_userinfo,snsapi_timeline,snsapi_friend"
	nonceStr = "weread"

	deviceName = "BOOX"
	deviceType = 3

	// Complete device fingerprint of the 2.1.2 Android client running on an
	// Onyx BOOX e-ink device. The server identifies clients by the UA plus
	// version headers, and changing any of them may trigger risk control, so
	// this matches the reference implementation byte for byte.
	userAgent  = "WeRead/2.1.2 WRBrand/Onyx wr_eink Dalvik/2.1.0 (Linux; U; Android 11; BOOX Build/onyx)"
	appVersion = "2.1.2.10245900"

	maxResponseBytes = 16 << 20
)

// Credentials is the four-part credential set produced by login and refresh,
// mapping one-to-one to the fields persisted in SQLite.
type Credentials struct {
	Vid          string
	AccessToken  string
	RefreshToken string
	DeviceID     string
}

// Client is a protocol client; a custom *http.Client can be injected for testing.
type Client struct {
	HTTP *http.Client
	// OnRefresh is called synchronously after each successful credential refresh
	// (before waiting callers return) so rotated credentials can be persisted
	// immediately. It must be set before the Client is first used.
	OnRefresh func(next *Credentials)

	refreshMu sync.Mutex
	refreshes map[string]*refreshCall
}

// refreshCall represents the most recent (possibly still running) credential
// refresh for an account. When several requests discover an expired session at
// once, later ones reuse the earlier result instead of consuming refreshToken twice.
type refreshCall struct {
	source   *Credentials
	done     chan struct{}
	next     *Credentials
	err      error
	finished time.Time
}

func NewClient() *Client {
	return &Client{HTTP: &http.Client{
		Timeout: 70 * time.Second,
		// Redirects are treated as errors by the protocol; never follow them.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, refreshes: make(map[string]*refreshCall)}
}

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

// authHeaders returns the authentication headers for business endpoints:
// vid and accessToken are sent directly as request headers, equivalent to
// the web client's Cookie.
func authHeaders(creds *Credentials) map[string]string {
	return map[string]string{
		"vid":         creds.Vid,
		"accessToken": creds.AccessToken,
	}
}

// checkBusinessCode inspects the business response envelope: errCode -2012 maps
// to an expired session, and any other non-zero value becomes an error.
// Non-JSON responses or ones without errCode are treated as success.
func checkBusinessCode(body []byte) error {
	var envelope struct {
		ErrCode json.Number `json:"errCode"`
		ErrMsg  string      `json:"errMsg"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil
	}
	if envelope.ErrCode.String() == "-2012" {
		return ErrSessionExpired
	}
	if n, err := envelope.ErrCode.Int64(); err == nil && n != 0 {
		return fmt.Errorf("errCode=%s errMsg=%q", envelope.ErrCode.String(), envelope.ErrMsg)
	}
	return nil
}

// ErrSessionExpired indicates that the server considers the session invalid
// (errCode -2012 / HTTP 401); callers should refresh credentials and retry once.
var ErrSessionExpired = errors.New("会话已过期")

// sign reproduces the tamper-proof signature checked by the server:
// lowercase hex SHA-256 of timestamp + deviceId + random.
func sign(timestampMs int64, deviceID string, random int) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d%s%d", timestampMs, deviceID, random)))
	return hex.EncodeToString(sum[:])
}

func (c *Client) do(ctx context.Context, method, rawURL string, headers map[string]string, body []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, rawURL, bytes.NewReader(body))
	if err != nil {
		return nil, 0, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if body != nil {
		req.Header.Set("content-type", "application/json; charset=UTF-8")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return data, resp.StatusCode, err
	}
	return data, resp.StatusCode, nil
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

// rawString handles fields such as vid that the server may return as a string
// or an integer.
func rawString(raw json.RawMessage) string {
	s := string(raw)
	if s == "null" {
		return ""
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		var unquoted string
		if err := json.Unmarshal(raw, &unquoted); err == nil {
			return unquoted
		}
	}
	return s
}

// randIntn returns a cryptographically secure random int in [0, n).
func randIntn(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		// An unavailable entropy source is fatal, so terminate immediately.
		panic("upstream: crypto/rand unavailable: " + err.Error())
	}
	return int(v.Int64())
}

func randomDigits(n int) string {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte('0' + randIntn(10))
	}
	return string(out)
}

// NewDeviceID generates an e-ink device ID: the eink334691225 prefix followed by
// a zero-padded 19-digit decimal of a 63-bit random number.
func NewDeviceID() string {
	v, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 63))
	if err != nil {
		panic("upstream: crypto/rand unavailable: " + err.Error())
	}
	return fmt.Sprintf("eink334691225%019d", v.Int64())
}

func newInstallID() string {
	return "eink31" + randomDigits(26)
}

func unixMilli() int64 { return time.Now().UnixMilli() }
