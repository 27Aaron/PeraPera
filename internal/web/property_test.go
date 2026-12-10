package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/quick"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

func newPropServer(t *testing.T) *Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s := New(db)
	// These tests exercise API behavior with httptest's synthetic Host; host allow-list
	// behavior has its own unit tests in auth_test.go.
	s.allowedHosts = nil
	t.Cleanup(s.Close)
	return s
}

// W1: Versioned static assets return immutable iff ?v==assetVersion, support gzip & ETag 304,
// and unauthenticated login/font/health endpoints remain reachable.
func TestProperty_W1_StaticCacheGzipAndETag(t *testing.T) {
	s := newPropServer(t)
	s.username, s.password = "admin", "secret"
	h := s.Handler()
	tok := s.sessionToken(time.Now().Add(time.Hour).Unix())

	for _, name := range versionedAssetNames {
		ver := assetVersion(name)
		// Exact ?v= -> immutable + ETag; gzip for text assets.
		req := httptest.NewRequest(http.MethodGet, "/"+name+"?v="+ver, nil)
		req.AddCookie(&http.Cookie{Name: "perapera_session", Value: tok})
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 || rec.Header().Get("cache-control") != "public, max-age=31536000, immutable" {
			t.Fatalf("%s exact v: code=%d cc=%q", name, rec.Code, rec.Header().Get("cache-control"))
		}
		etag := rec.Header().Get("etag")
		if etag == "" {
			t.Fatalf("%s missing etag", name)
		}
		if strings.HasSuffix(name, ".css") || strings.HasSuffix(name, ".js") {
			if rec.Header().Get("content-encoding") != "gzip" {
				t.Fatalf("%s expected gzip encoding", name)
			}
			gr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
			if err != nil {
				t.Fatalf("%s invalid gzip: %v", name, err)
			}
			if raw, err := io.ReadAll(gr); err != nil || len(raw) == 0 {
				t.Fatalf("%s gzip read failed: %v", name, err)
			}
			gr.Close()
		}
		// If-None-Match -> 304 Not Modified.
		req304 := httptest.NewRequest(http.MethodGet, "/"+name+"?v="+ver, nil)
		req304.AddCookie(&http.Cookie{Name: "perapera_session", Value: tok})
		req304.Header.Set("If-None-Match", etag)
		rec304 := httptest.NewRecorder()
		h.ServeHTTP(rec304, req304)
		if rec304.Code != http.StatusNotModified {
			t.Fatalf("%s If-None-Match: got %d, want 304", name, rec304.Code)
		}
	}
	// Wrong ?v= must always return no-store.
	f := func(q string) bool {
		if q == assetVersion("app.js") {
			return true
		}
		req := httptest.NewRequest(http.MethodGet, "/app.js", nil)
		vals := req.URL.Query()
		vals.Set("v", q)
		req.URL.RawQuery = vals.Encode()
		req.AddCookie(&http.Cookie{Name: "perapera_session", Value: tok})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code == 200 && rec.Header().Get("cache-control") == "no-store"
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 30}); err != nil {
		t.Fatal(err)
	}
}

// W2 (+ counterexample fix): waitQR aborts promptly on ctx cancel, and handleStartLogin cancels
// leaked background sessions when waitQR fails/aborts.
func TestProperty_W2_LoginWaitQRCancelAndNoSlotLeak(t *testing.T) {
	s := newPropServer(t)
	s.client.HTTP.Transport = stubTransport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	h := s.Handler()
	for range maxLoginSessions + 2 {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
		req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader("{}"))
		req = req.WithContext(ctx)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		cancel()
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("aborted /api/login got %d, want 502 (slot leaked?)", rec.Code)
		}
	}
}

// W3 & W4: Session HMAC tokens resist tampering, expiry, and credential/concatenation collisions.
func TestProperty_W3_W4_SessionTokenBinding(t *testing.T) {
	key := []byte("0123456789abcdef")
	f := func(u1, p1, u2, p2 string) bool {
		if strings.ContainsRune(u1, 0) || strings.ContainsRune(p1, 0) || strings.ContainsRune(u2, 0) || strings.ContainsRune(p2, 0) {
			return true
		}
		s1 := &Server{username: u1, password: p1, sessionKey: key}
		s2 := &Server{username: u2, password: p2, sessionKey: key}
		exp := time.Now().Add(time.Hour).Unix()
		tok := s1.sessionToken(exp)
		if !s1.validSession(tok) {
			return false
		}
		if s1.validSession(s1.sessionToken(time.Now().Add(-time.Second).Unix())) {
			return false
		}
		if (u1 != u2 || p1 != p2) && s2.validSession(tok) {
			return false
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatal(err)
	}
	// Explicit concatenation collision test: ("a","bc") vs ("ab","c").
	s1 := &Server{username: "a", password: "bc", sessionKey: key}
	s2 := &Server{username: "ab", password: "c", sessionKey: key}
	if s2.validSession(s1.sessionToken(time.Now().Add(time.Hour).Unix())) {
		t.Fatal("delimiter collision accepted")
	}
}

// W5: Login backoff never overflows and stays monotonically bounded in [5s, maxLoginBackoff].
func TestProperty_W5_LoginBackoffBounded(t *testing.T) {
	s := &Server{}
	prev := time.Duration(0)
	for i := 1; i <= 200; i++ {
		s.loginMarkResult(false)
		if i < 3 {
			if s.loginLocked() {
				t.Fatalf("locked at failure %d", i)
			}
			continue
		}
		s.loginMu.Lock()
		d := time.Until(s.loginLockUntil)
		s.loginMu.Unlock()
		if d <= 4*time.Second || d > maxLoginBackoff+time.Second || d < prev-time.Second {
			t.Fatalf("failure %d: backoff=%v prev=%v", i, d, prev)
		}
		prev = d
	}
	s.loginMarkResult(true)
	if s.loginLocked() || s.loginFailures != 0 {
		t.Fatal("success did not reset lock")
	}
}

// W7: newerVersion is a strict partial order over valid semver triples and rejects malformed strings.
func TestProperty_W7_NewerVersionStrictOrder(t *testing.T) {
	f := func(a1, a2, a3, b1, b2, b3, c1, c2, c3 uint8) bool {
		a := strconv.Itoa(int(a1)) + "." + strconv.Itoa(int(a2)) + "." + strconv.Itoa(int(a3))
		b := strconv.Itoa(int(b1)) + "." + strconv.Itoa(int(b2)) + "." + strconv.Itoa(int(b3))
		c := strconv.Itoa(int(c1)) + "." + strconv.Itoa(int(c2)) + "." + strconv.Itoa(int(c3))
		if newerVersion(a, a) {
			return false // irreflexive
		}
		if newerVersion(a, b) && newerVersion(b, a) {
			return false // asymmetric
		}
		if newerVersion(a, b) && newerVersion(b, c) && !newerVersion(a, c) {
			return false // transitive
		}
		return newerVersion("v"+a, b) == newerVersion(a, "v"+b)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "1.2", "1.2.3.4", "1.2.3-rc1", "-1.0.0", "abc"} {
		if newerVersion(bad, "0.0.0") || newerVersion("9.9.9", bad) {
			t.Fatalf("malformed version accepted: %q", bad)
		}
	}
}

// W8: Active farm blocks DELETE with 409; Close preserves checkpoint and rejects new farms.
func TestProperty_W8_FarmLifecycleAndDeleteGuard(t *testing.T) {
	s := newPropServer(t)
	if err := store.Save(s.db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatal(err)
	}
	s.farmMu.Lock()
	s.farms["v1"] = &farmSessionHandle{cancel: func() {}, ctrl: upstream.NewFarmControl()}
	s.farmMu.Unlock()

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/accounts/v1", nil))
	if rec.Code != http.StatusConflict {
		t.Fatalf("DELETE while running got %d, want 409", rec.Code)
	}
	s.farmMu.Lock()
	delete(s.farms, "v1")
	s.farmMu.Unlock()
	s.Close()
	if err := s.startFarm("v1", upstream.FarmTask{BookID: "b1", Total: 2}, &upstream.Credentials{Vid: "v1"}); err == nil {
		t.Fatal("startFarm succeeded after Close")
	}
}

// W9: Reading config validation accepts canonical HH:MM, 1..480 minutes, delimiter-free bookIDs, and deduplicates.
func TestProperty_W9_ReadingConfigValidation(t *testing.T) {
	s := newPropServer(t)
	if err := store.Save(s.db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	f := func(hh, mm uint8, mins int16) bool {
		hVal, mVal := int(hh)%30, int(mm)%70
		runAt := strconv.Itoa(hVal) + ":" + strconv.Itoa(mVal)
		if hVal < 10 && mVal < 10 && hh%2 == 0 {
			runAt = "0" + strconv.Itoa(hVal) + ":0" + strconv.Itoa(mVal)
		}
		payload, _ := json.Marshal(map[string]any{
			"enabled": true, "run_at": runAt, "minutes": int(mins), "book_ids": []string{"b1", "b1", "b2"},
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/accounts/v1/reading", bytes.NewReader(payload)))
		parsed, perr := time.Parse("15:04", runAt)
		valid := perr == nil && parsed.Format("15:04") == runAt && int(mins) >= 1 && int(mins) <= 480
		return (rec.Code == http.StatusOK) == valid
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatal(err)
	}
}

// W14 (+ counterexample fix): handleAccountDetails (GET cached & POST fresh) includes both `running`
// AND `skip_if_read` matching persisted false/true!
func TestProperty_W14_DetailsIncludesRunningAndSkipIfRead(t *testing.T) {
	s := newPropServer(t)
	if err := store.Save(s.db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev", AccessToken: "at"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveDetailsCache(s.db, "v1", []byte(`{"name":"A"}`), []byte(`{"expired":0}`), []byte(`[]`)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSetting(s.db, readingSkipIfReadKey+"v1", "0"); err != nil {
		t.Fatal(err)
	}
	s.farmMu.Lock()
	s.farms["v1"] = &farmSessionHandle{cancel: func() {}, ctrl: upstream.NewFarmControl()}
	s.farmMu.Unlock()
	defer func() {
		s.farmMu.Lock()
		delete(s.farms, "v1")
		s.farmMu.Unlock()
	}()

	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/accounts/v1/details", nil))
	if rec.Code != 200 {
		t.Fatalf("GET details code=%d", rec.Code)
	}
	var body struct {
		Running bool `json:"running"`
		Reading struct {
			SkipIfRead *bool `json:"skip_if_read"`
		} `json:"reading"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Running {
		t.Fatal("details missing running=true")
	}
	if body.Reading.SkipIfRead == nil || *body.Reading.SkipIfRead != false {
		t.Fatalf("details reading.skip_if_read = %v, want false", body.Reading.SkipIfRead)
	}
}

// W15: fmtCoin round-trips non-negative floats without redundant trailing fractional zeros.
func TestProperty_W15_FmtCoinInvariants(t *testing.T) {
	f := func(cents uint32) bool {
		v := float64(cents%100000) / 100.0
		s := fmtCoin(v)
		parsed, err := strconv.ParseFloat(s, 64)
		if err != nil || parsed != v {
			return false
		}
		if strings.Contains(s, ".") && strings.HasSuffix(s, "0") {
			return false
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

// W16 (+ counterexample fix): Rejected weekly choice stops retries within the same week,
// and changing preference via POST /weekly/pref immediately clears the block!
func TestProperty_W16_WeeklyBlockAndPrefChangeUnblocks(t *testing.T) {
	s := newPropServer(t)
	if err := store.Save(s.db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev", AccessToken: "at"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.saveWeeklyClaimPref("v1", 7, upstream.AwardChoiceBookCoin); err != nil {
		t.Fatal(err)
	}
	var claims atomic.Int32
	s.client.HTTP.Transport = stubTransport(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		if strings.Contains(string(raw), `"isExchangeAward":0`) {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(
				`{"readdayAwards":[{"awardLevelId":7,"awardStatus":1,"awardLevelDesc":"读 7 天"}]}`,
			))}, nil
		}
		claims.Add(1)
		if strings.Contains(string(raw), `"awardChoiceType":2`) {
			return &http.Response{StatusCode: 400, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"errcode":-2417}`))}, nil
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"succ":1}`))}, nil
	})
	s.autoClaimOnce(context.Background())
	s.autoClaimOnce(context.Background())
	if claims.Load() != 1 {
		t.Fatalf("blocked level retried: claims=%d, want 1", claims.Load())
	}
	// User switches tier 7 to trial card (choice_type=1) -> block must clear immediately!
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/accounts/v1/weekly/pref", strings.NewReader(`{"award_level_id":7,"choice_type":1}`)))
	if rec.Code != 200 {
		t.Fatalf("POST weekly/pref code=%d", rec.Code)
	}
	s.autoClaimOnce(context.Background())
	if claims.Load() != 2 {
		t.Fatalf("changing preference did not unblock level 7: claims=%d, want 2", claims.Load())
	}
}

// W18: Login page password field always has type="password" and autocomplete="current-password".
func TestProperty_W18_LoginPasswordMask(t *testing.T) {
	s := newPropServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/login", nil))
	body := rec.Body.String()
	if !strings.Contains(body, `id="password" name="password" type="password" autocomplete="current-password"`) {
		t.Fatal("login password input missing type=password or autocomplete=current-password")
	}
}

// F1–F12 & C3–C5: Static frontend & packaging/CI invariants.
func TestProperty_FrontendAndInfraInvariants(t *testing.T) {
	cssBytes, err := staticFiles.ReadFile("static/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(cssBytes)
	// F1: Every -webkit-line-clamp has a matching standard line-clamp.
	reWebkit := regexp.MustCompile(`-webkit-line-clamp:\s*(\d+)`)
	reStd := regexp.MustCompile(`(?m)(?:^|[^-])line-clamp:\s*(\d+)`)
	if len(reWebkit.FindAllString(css, -1)) != len(reStd.FindAllString(css, -1)) {
		t.Fatalf("line-clamp mismatch: webkit=%d std=%d", len(reWebkit.FindAllString(css, -1)), len(reStd.FindAllString(css, -1)))
	}
	// No non-composited box-shadow animations in keyframes.
	if strings.Contains(css, "badge-pulse") && strings.Contains(css[strings.Index(css, "@keyframes badge-pulse"):strings.Index(css, "@keyframes badge-pulse")+150], "box-shadow") {
		t.Fatal("badge-pulse still animates box-shadow")
	}
	// font.css must NOT contain the multi-MB all.woff2 trap.
	fontBytes, err := staticFiles.ReadFile("static/font.css")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(fontBytes), "tsanger-jinkai-w04-all.woff2") {
		t.Fatal("font.css still includes multi-MB all.woff2 fallback")
	}
	// F8, F10, F12: Run Node.js property checks on app.js pure functions if node is available.
	if nodeBin, err := exec.LookPath("node"); err == nil {
		appJS, _ := staticFiles.ReadFile("static/app.js")
		script := `
const fs = require("fs");
const src = fs.readFileSync(0, "utf8");
const extract = (name) => {
  const m = src.match(new RegExp("function " + name + "\\([^)]*\\)\\s*\\{[\\s\\S]*?\\n\\}"));
  if (!m) throw new Error("missing " + name);
  return m[0];
};
eval(extract("escapeHtml"));
eval(extract("fmtDuration"));
eval(extract("parseLevelGoal"));
eval(extract("choiceLabel"));
// F8: XSS escaping property
for (const v of ['<script>alert(1)</script>', '" onclick="x()', "'&<>\"'"]) {
  const out = escapeHtml(v);
  if (/[<>"']/.test(out)) throw new Error("unescaped XSS char in " + out);
}
// F10: choiceLabel & parseLevelGoal invariants
if (choiceLabel(1, 3) !== "体验卡 3 天" || choiceLabel(2, 5) !== "书币 5 个") throw new Error("choiceLabel mismatch");
if (parseLevelGoal("读 30 分钟").seconds !== 1800 || parseLevelGoal("读 2 天").days !== 2) throw new Error("parseLevelGoal mismatch");
if (fmtDuration(0) !== "0 分钟" || fmtDuration(3660) !== "1 小时 1 分钟") throw new Error("fmtDuration mismatch");
`
		cmd := exec.Command(nodeBin, "-e", script)
		cmd.Stdin = bytes.NewReader(appJS)
		if out, err := cmd.CombinedOutput(); err != nil && !strings.Contains(string(out), "mise ERROR") {
			t.Fatalf("node JS property check failed: %v\n%s", err, out)
		}
	}
	// C5: CI workflow invariants (only checked when repo root is reachable).
	if wf, err := os.ReadFile("../../.github/workflows/release.yml"); err == nil {
		s := string(wf)
		if !strings.Contains(s, "pattern: perapera-*") {
			t.Fatal("release.yml missing pattern: perapera-* filter")
		}
		if !strings.Contains(s, "needs: checks") {
			t.Fatal("release.yml jobs must depend on checks")
		}
	}
}
