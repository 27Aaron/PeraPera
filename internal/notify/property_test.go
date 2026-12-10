package notify

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/quick"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func withMockTransport(t *testing.T, rt http.RoundTripper) {
	t.Helper()
	old := httpClient.Transport
	httpClient.Transport = rt
	t.Cleanup(func() { httpClient.Transport = old })
}

// N1: Every push channel rejects non-2xx HTTP statuses, non-JSON bodies, and provider error codes.
func TestProperty_N1_RejectsNon2xxAndInvalidJSON(t *testing.T) {
	channels := []struct {
		typ    string
		params map[string]string
	}{
		{TypeBark, map[string]string{"device_key": "k", "server": "https://bark.test"}},
		{TypeTelegram, map[string]string{"bot_token": "tok", "chat_id": "123"}},
		{TypeServerChan, map[string]string{"send_key": "sk"}},
		{TypePushPlus, map[string]string{"token": "pt"}},
	}
	for _, ch := range channels {
		for _, status := range []int{400, 401, 403, 404, 429, 500, 502, 503} {
			withMockTransport(t, rtFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"code":200,"ok":true}`))}, nil
			}))
			if err := Send(context.Background(), ch.typ, ch.params, "t", "b"); err == nil {
				t.Fatalf("%s accepted HTTP %d", ch.typ, status)
			}
		}
		for _, badBody := range []string{"", "<html>error</html>", "not-json", `{"code":500,"ok":false,"message":"fail"}`} {
			withMockTransport(t, rtFunc(func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(badBody))}, nil
			}))
			if err := Send(context.Background(), ch.typ, ch.params, "t", "b"); err == nil {
				t.Fatalf("%s accepted invalid/error body %q", ch.typ, badBody)
			}
		}
	}
}

// N2 (+ counterexample fix): Secrets NEVER leak in transport errors OR echoed HTTP error bodies.
func TestProperty_N2_SecretsNeverLeakInErrors(t *testing.T) {
	f := func(raw string) bool {
		secret := "SEC_" + strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
				return r
			}
			return -1
		}, raw)
		if len(secret) < 8 {
			secret += "12345678"
		}
		cases := []struct {
			typ    string
			params map[string]string
		}{
			{TypeBark, map[string]string{"device_key": secret, "server": "https://bark.test"}},
			{TypeTelegram, map[string]string{"bot_token": secret, "chat_id": "1"}},
			{TypeServerChan, map[string]string{"send_key": secret}},
			{TypePushPlus, map[string]string{"token": secret}},
		}
		// 1. Transport error (*url.Error embedding URL with secret).
		for _, tc := range cases {
			withMockTransport(t, rtFunc(func(r *http.Request) (*http.Response, error) {
				return nil, &url.Error{Op: "Post", URL: r.URL.String(), Err: errors.New("dial tcp timeout")}
			}))
			err := Send(context.Background(), tc.typ, tc.params, "t", "b")
			if err == nil || strings.Contains(err.Error(), secret) {
				return false
			}
		}
		// 2. Upstream proxy echoing the secret back inside a 502 error page!
		for _, tc := range cases {
			withMockTransport(t, rtFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: 502,
					Body:       io.NopCloser(strings.NewReader("upstream failed for path " + r.URL.String() + " key=" + secret)),
				}, nil
			}))
			err := Send(context.Background(), tc.typ, tc.params, "t", "b")
			if err == nil || strings.Contains(err.Error(), secret) {
				return false
			}
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 25}); err != nil {
		t.Fatal(err)
	}
}

// N3: Non-2xx error body is included (trimmed) and strictly bounded in size.
func TestProperty_N3_Non2xxErrorBodyBounded(t *testing.T) {
	for _, size := range []int{0, 20, 2048, 32768} {
		payload := strings.Repeat("x", size)
		withMockTransport(t, rtFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 500, Body: io.NopCloser(strings.NewReader(payload))}, nil
		}))
		err := Send(context.Background(), TypeBark, map[string]string{"device_key": "k", "server": "https://bark.test"}, "t", "b")
		if err == nil {
			t.Fatalf("size=%d: want error", size)
		}
		if !strings.Contains(err.Error(), "HTTP 500") {
			t.Fatalf("size=%d: missing HTTP 500 in %q", size, err.Error())
		}
		if len(err.Error()) > 2200 {
			t.Fatalf("size=%d: error length %d exceeds bound", size, len(err.Error()))
		}
	}
}
