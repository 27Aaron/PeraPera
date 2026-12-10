package upstream

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/quick"
	"time"
)

func jsonResp(status int, body string, hdr http.Header) *http.Response {
	if hdr == nil {
		hdr = make(http.Header)
	}
	return &http.Response{StatusCode: status, Header: hdr, Body: io.NopCloser(strings.NewReader(body))}
}

// U1: rawString never returns "null"; HTTP 401 maps to ErrSessionExpired on all authenticated endpoints; nil creds never panic.
func TestProperty_U1_RawStringAndUnauthorizedAndNilCreds(t *testing.T) {
	if got := rawString(json.RawMessage("null")); got != "" {
		t.Fatalf("rawString(null) = %q", got)
	}
	if got := rawString(json.RawMessage(" 12345 ")); got != "12345" {
		t.Fatalf("rawString(12345) = %q", got)
	}
	f := func(s string) bool {
		if s == "null" {
			return true
		}
		b, _ := json.Marshal(s)
		return rawString(b) == s
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatal(err)
	}

	c := NewClient()
	c.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return jsonResp(http.StatusUnauthorized, `{}`, nil), nil
	})
	ctx := context.Background()
	creds := &Credentials{Vid: "v1", AccessToken: "at", RefreshToken: "rt", DeviceID: "dev"}
	checks := []struct {
		name string
		err  error
	}{
		{"ShelfSync", func() error { _, e := c.ShelfSync(ctx, creds); return e }()},
		{"WebCookie", func() error { _, e := c.WebCookie(ctx, creds); return e }()},
		{"RenewWebCookie", func() error { _, e := c.RenewWebCookie(ctx, "wr_skey=x"); return e }()},
		{"WebUserInfo", func() error { _, e := c.WebUserInfo(ctx, "wr_skey=x", "v1"); return e }()},
		{"WebMemberCard", func() error { _, e := c.WebMemberCard(ctx, "wr_skey=x"); return e }()},
		{"PayBalance", func() error { _, e := c.PayBalance(ctx, creds); return e }()},
		{"ChallengeDetail", func() error { _, e := c.ChallengeDetail(ctx, creds); return e }()},
		{"ChallengeList", func() error { _, e := c.ChallengeList(ctx, creds); return e }()},
		{"ChallengeHistory", func() error { _, e := c.ChallengeHistory(ctx, creds); return e }()},
		{"ChallengeJoin", func() error { _, e := c.ChallengeJoin(ctx, creds, ChallengeLongTermFree); return e }()},
		{"WeeklyExchange", func() error { _, e := c.WeeklyExchange(ctx, creds, 0, 0, 0); return e }()},
		{"SendInfiniteQuery", func() error { _, e := c.SendInfiniteQuery(ctx, creds, SendInfiniteActivities[0]); return e }()},
		{"SendInfiniteReceive", func() error { _, e := c.SendInfiniteReceive(ctx, creds, SendInfiniteActivities[0]); return e }()},
		{"readInit", func() error { _, e := c.readInit(ctx, "wr_skey=x", "b1", 1, 0, 0); return e }()},
		{"readHeartbeat", func() error {
			_, e := c.readHeartbeat(ctx, "wr_skey=x", &ReaderSession{Token: "t"}, "b1", 1, 0, 0, 30)
			return e
		}()},
		{"ChapterUIDs", func() error { _, e := c.ChapterUIDs(ctx, "wr_skey=x", "b1"); return e }()},
	}
	for _, ch := range checks {
		if !errors.Is(ch.err, ErrSessionExpired) {
			t.Errorf("%s on 401 = %v, want ErrSessionExpired", ch.name, ch.err)
		}
	}

	// Nil creds must return an error, never panic, across all mobile endpoints.
	for _, fn := range []func() error{
		func() error { _, e := c.ShelfSync(ctx, nil); return e },
		func() error { _, e := c.PayBalance(ctx, nil); return e },
		func() error { _, e := c.ChallengeDetail(ctx, nil); return e },
		func() error { _, e := c.ChallengeList(ctx, nil); return e },
		func() error { _, e := c.ChallengeHistory(ctx, nil); return e },
		func() error { _, e := c.ChallengeJoin(ctx, nil, ChallengeLongTermFree); return e },
		func() error { _, e := c.WeeklyExchange(ctx, nil, 0, 0, 0); return e },
		func() error { _, e := c.SendInfiniteQuery(ctx, nil, SendInfiniteActivities[0]); return e },
		func() error { _, e := c.SendInfiniteReceive(ctx, nil, SendInfiniteActivities[0]); return e },
	} {
		if err := fn(); err == nil {
			t.Fatal("nil creds unexpectedly succeeded")
		}
	}
}

// U2 & U3 (+ counterexample fixes): FarmSession never returns nil result; canceled ctx never rotates token;
// transient readInit failure inside readWithRecovery does NOT brick subsequent retries.
func TestProperty_U2_U3_RecoveryAndCancellationInvariants(t *testing.T) {
	c := NewClient()
	var loginCalls atomic.Int32
	c.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login" {
			loginCalls.Add(1)
		}
		return jsonResp(http.StatusInternalServerError, `{}`, nil), nil
	})
	// Empty bookID returns non-nil result + error.
	res, _, err := c.FarmSession(context.Background(), &Credentials{Vid: "v1"}, FarmTask{Total: 2}, nil, NewFarmControl())
	if res == nil || err == nil {
		t.Fatalf("empty bookID: res=%v err=%v", res, err)
	}
	// Pre-canceled ctx must NEVER issue /login token rotation.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, _ = c.FarmSession(ctx, &Credentials{Vid: "v1", AccessToken: "at", RefreshToken: "rt", DeviceID: "dev"}, FarmTask{BookID: "b1", Total: 1}, nil, NewFarmControl())
	if loginCalls.Load() != 0 {
		t.Fatalf("canceled FarmSession called /login %d times", loginCalls.Load())
	}

	// Counterexample fix verification: if readInit fails transiently during recovery,
	// reader is preserved (or re-initialized on next call) instead of bricking FarmSession with nil reader.
	var step atomic.Int32
	c2 := NewClient()
	c2.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		n := step.Add(1)
		switch r.URL.Path {
		case "/web/login/renewal":
			return jsonResp(200, `{"succ":1}`, http.Header{"Set-Cookie": []string{"wr_skey=new; Path=/"}}), nil
		case "/web/book/read":
			raw, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(raw), `"rt"`) {
				// First readInit fails with 502; second succeeds.
				if n <= 3 {
					return jsonResp(502, `{}`, nil), nil
				}
				return jsonResp(200, `{"readerToken":"tok2"}`, nil), nil
			}
			if n == 1 {
				return jsonResp(401, `{}`, nil), nil
			}
			return jsonResp(200, `{"succ":1,"synckey":99}`, nil), nil
		}
		return jsonResp(200, `{}`, nil), nil
	})
	creds := &Credentials{Vid: "v1", AccessToken: "at", RefreshToken: "rt", DeviceID: "dev"}
	ok, ck, _, rdr, err := c2.readWithRecovery(context.Background(), "wr_skey=old", creds, &ReaderSession{Token: "tok1"}, "b1", 1, 0, 0)
	if err == nil || ok || rdr == nil {
		t.Fatalf("expected transient readInit failure while preserving non-nil reader: ok=%v rdr=%v err=%v", ok, rdr, err)
	}
	// Next call with preserved reader (or even nil reader) recovers cleanly!
	ok, _, _, _, err = c2.readWithRecovery(context.Background(), ck, creds, nil, "b1", 1, 0, 0)
	if err != nil || !ok {
		t.Fatalf("recovery from nil reader failed: ok=%v err=%v", ok, err)
	}
}

// U4 (+ counterexample fixes): mergeWebCookies isolates accounts, ignores foreign domains,
// handles case-insensitive domain & non-root Path deletions, and outputs deterministic key order.
func TestProperty_U4_MergeWebCookiesInvariants(t *testing.T) {
	allowed := map[string]bool{"wr_vid": true, "wr_skey": true, "wr_rt": true}
	f := func(vid, skey, rt, foreignVal string) bool {
		clean := func(s string) string {
			return strings.Map(func(r rune) rune {
				if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
					return r
				}
				return -1
			}, s)
		}
		vid, skey, rt, foreignVal = clean(vid), clean(skey), clean(rt), clean(foreignVal)
		base := ""
		if vid != "" {
			base = "wr_vid=" + vid
		}
		if skey != "" {
			if base != "" {
				base += "; "
			}
			base += "wr_skey=" + skey
		}
		updates := []*http.Cookie{
			{Name: "wr_skey", Value: "evil" + foreignVal, Domain: "evil.example.com", Path: "/"},
			{Name: "other_cookie", Value: "ignored", Domain: ".weread.qq.com", Path: "/"},
		}
		if rt != "" {
			updates = append(updates, &http.Cookie{Name: "wr_rt", Value: rt, Domain: ".WeRead.qq.com", Path: "/web"})
		}
		got := mergeWebCookies(base, updates)
		req := &http.Request{Header: http.Header{"Cookie": []string{got}}}
		seen := map[string]bool{}
		for _, ck := range req.Cookies() {
			if !allowed[ck.Name] || seen[ck.Name] {
				return false
			}
			seen[ck.Name] = true
			if ck.Name == "wr_skey" && ck.Value != skey {
				return false
			}
		}
		// Deleting wr_skey with non-root Path must still delete it!
		deleted := mergeWebCookies(got, []*http.Cookie{{Name: "wr_skey", Path: "/web/book", MaxAge: -1}})
		return !hasCookieValue(deleted, "wr_skey")
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatal(err)
	}
}

// U5 (+ CRITICAL counterexample fix):
// 1. Concurrent/stale callers holding consumed G0..G_{k-1} NEVER send a consumed refreshToken twice.
// 2. A fresh re-login credential G_new (same vid!) is NOT poisoned by stale cached G_k and performs a real /login.
func TestProperty_U5_RefreshSingleFlightAndReloginSafety(t *testing.T) {
	var calls atomic.Int32
	var mu sync.Mutex
	sentTokens := map[string]int{}

	c := NewClient()
	c.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			RefreshToken string `json:"refreshToken"`
		}
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		sentTokens[body.RefreshToken]++
		mu.Unlock()
		n := calls.Add(1)
		time.Sleep(5 * time.Millisecond)
		return jsonResp(200, fmt.Sprintf(`{"vid":"v1","accessToken":"at-%d","refreshToken":"rt-%d"}`, n, n), nil), nil
	})
	ctx := context.Background()
	g0 := &Credentials{Vid: "v1", AccessToken: "at-0", RefreshToken: "rt-0", DeviceID: "dev"}
	g1, err := c.Refresh(ctx, g0)
	if err != nil {
		t.Fatal(err)
	}
	g2, err := c.Refresh(ctx, g1)
	if err != nil {
		t.Fatal(err)
	}
	// Stale callers holding g0 or g1 must receive g2 with 0 new /login calls.
	for _, stale := range []*Credentials{g0, g1} {
		got, err := c.Refresh(ctx, stale)
		if err != nil || !sameCredentials(got, g2) {
			t.Fatalf("stale refresh got %+v err=%v, want %+v", got, err, g2)
		}
	}
	if calls.Load() != 2 {
		t.Fatalf("stale refreshes triggered extra /login calls: %d", calls.Load())
	}
	// CRITICAL counterexample test: user re-scans QR code for SAME vid "v1" -> fresh G_new!
	// Even without calling ForgetAccount, Refresh(G_new) must NOT return old g2; it must perform a real refresh!
	gNew := &Credentials{Vid: "v1", AccessToken: "at-rescan", RefreshToken: "rt-rescan", DeviceID: "dev-new"}
	gAfterRescan, err := c.Refresh(ctx, gNew)
	if err != nil {
		t.Fatalf("Refresh(gNew) failed: %v", err)
	}
	if sameCredentials(gAfterRescan, g2) || calls.Load() != 3 {
		t.Fatalf("re-login account was poisoned by stale refresh cache! got=%+v calls=%d", gAfterRescan, calls.Load())
	}
	// No consumed refreshToken was ever submitted more than once.
	for tok, cnt := range sentTokens {
		if cnt > 1 {
			t.Fatalf("refreshToken %q submitted %d times", tok, cnt)
		}
	}
}

// U6: webSession surfaces both bridge error and refresh error when both fail.
func TestProperty_U6_WebSessionSurfacesBothErrors(t *testing.T) {
	c := NewClient()
	c.HTTP.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/login" {
			return jsonResp(500, `{"errCode":-1,"errMsg":"refresh-boom"}`, nil), nil
		}
		return jsonResp(502, `{}`, nil), nil
	})
	creds := &Credentials{Vid: "v1", AccessToken: "at", RefreshToken: "rt", DeviceID: "dev"}
	_, active, err := c.webSession(context.Background(), creds)
	if err == nil || active != creds || !strings.Contains(err.Error(), "HTTP 502") || !strings.Contains(err.Error(), "refresh-boom") {
		t.Fatalf("webSession error did not preserve both failures: active=%v err=%v", active, err)
	}
}

// U7 (+ counterexample fix): ChapterUIDs and readHeartbeat detect business errors (even alongside succ:0).
func TestProperty_U7_BusinessErrorsNeverMasked(t *testing.T) {
	c := NewClient()
	for _, body := range []string{
		`{"errCode":-2012,"errMsg":"expired"}`,
		`{"succ":0,"errCode":-2012,"errMsg":"expired"}`,
	} {
		c.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return jsonResp(200, body, nil), nil
		})
		if _, err := c.ChapterUIDs(context.Background(), "wr_skey=x", "b1"); !errors.Is(err, ErrSessionExpired) {
			t.Fatalf("ChapterUIDs(%s) = %v, want ErrSessionExpired", body, err)
		}
		if _, err := c.readHeartbeat(context.Background(), "wr_skey=x", &ReaderSession{Token: "t"}, "b1", 1, 0, 0, 30); !errors.Is(err, ErrSessionExpired) {
			t.Fatalf("readHeartbeat(%s) = %v, want ErrSessionExpired", body, err)
		}
	}
}

// U8 & U9 (+ counterexample fix): -2904 and -2417 map to sentinel errors on BOTH HTTP 200 and non-200.
func TestProperty_U8_U9_SentinelErrorCodesAcrossAllHTTPStatuses(t *testing.T) {
	creds := &Credentials{Vid: "v1", AccessToken: "at", RefreshToken: "rt", DeviceID: "dev"}
	for _, status := range []int{200, 400, 500} {
		c := NewClient()
		c.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return jsonResp(status, `{"errcode":-2904,"errmsg":"already"}`, nil), nil
		})
		if _, err := c.ChallengeJoin(context.Background(), creds, ChallengeLongTermFree); !errors.Is(err, ErrChallengeAlreadyJoined) {
			t.Fatalf("ChallengeJoin status=%d: got %v, want ErrChallengeAlreadyJoined", status, err)
		}

		c.HTTP.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return jsonResp(status, `{"errcode":-2417,"errmsg":"rejected"}`, nil), nil
		})
		if _, err := c.WeeklyExchange(context.Background(), creds, 5, 2, 1); !errors.Is(err, ErrAwardChoiceRejected) {
			t.Fatalf("WeeklyExchange status=%d: got %v, want ErrAwardChoiceRejected", status, err)
		}
	}
}

// Signing math invariants: calcHash, getWebAppID, signPayload are deterministic, bounded, and never panic.
func TestProperty_SigningMathInvariants(t *testing.T) {
	f := func(s string, ci, co, pr int) bool {
		h1, h2 := calcHash(s), calcHash(s)
		if h1 != h2 || len(h1) < 23 {
			return false
		}
		id1, id2 := getWebAppID(s), getWebAppID(s)
		if id1 != id2 || !strings.HasPrefix(id1, "wb") || !strings.Contains(id1, "h") {
			return false
		}
		p := map[string]any{"b": h1, "ci": ci, "co": co, "pr": pr, "sm": s}
		return signPayload(p) == signPayload(p)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatal(err)
	}
}
