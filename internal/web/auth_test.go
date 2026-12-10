package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
)

// TestPasswordlessHostCheck blocks a DNS-rebound page from reaching the API on a passwordless
// console: loopback names and IP literals are accepted, unlisted DNS names are rejected.
func TestPasswordlessHostCheck(t *testing.T) {
	s := &Server{sessionKey: []byte("k"), allowedHosts: []string{"localhost", "127.0.0.1", "::1"}}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := s.auth(next)
	for host, want := range map[string]int{
		"127.0.0.1:8080":         http.StatusOK,
		"localhost:8080":         http.StatusOK,
		"[::1]:8080":             http.StatusOK,
		"LOCALHOST:8080":         http.StatusOK,
		"192.168.1.5:8080":       http.StatusOK, // IP literals cannot be rebound origin names
		"[2001:db8::1]:8080":     http.StatusOK,
		"perapera.lan:8080":      http.StatusForbidden,
		"evil.example:8080":      http.StatusForbidden,
		"127.0.0.1.evil.example": http.StatusForbidden,
		"":                       http.StatusForbidden,
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("host %q: want %d, got %d", host, want, rec.Code)
		}
	}
}

// TestHostCheckSkippedWithAuthOrExplicitDisable verifies the host check only guards the
// passwordless default: with a password the cookie already binds the origin, and a Server with
// no allow-list (constructed directly by callers/tests) keeps the legacy behavior.
func TestHostCheckSkippedWithAuthOrExplicitDisable(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	authed := &Server{username: "u", password: "p", sessionKey: []byte("k")}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "evil.example:8080"
	req.AddCookie(&http.Cookie{Name: "perapera_session", Value: authed.sessionToken(time.Now().Add(time.Hour).Unix())})
	rec := httptest.NewRecorder()
	authed.auth(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("authenticated server: want 200, got %d", rec.Code)
	}

	open := &Server{sessionKey: []byte("k")} // nil allowedHosts = check disabled
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "evil.example:8080"
	rec = httptest.NewRecorder()
	open.auth(next).ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unconfigured server: want 200, got %d", rec.Code)
	}
}

func TestOriginAllowedHosts(t *testing.T) {
	contains := func(hosts []string, want string) bool {
		for _, h := range hosts {
			if h == want {
				return true
			}
		}
		return false
	}

	t.Setenv("PERAPERA_HOST", "127.0.0.1")
	t.Setenv("PERAPERA_ALLOWED_HOSTS", "")
	hosts := originAllowedHosts()
	for _, want := range []string{"localhost", "127.0.0.1", "::1"} {
		if !contains(hosts, want) {
			t.Fatalf("loopback bind: missing %q in %v", want, hosts)
		}
	}

	// An unset host uses the same loopback default as the binary.
	t.Setenv("PERAPERA_HOST", "")
	if hosts := originAllowedHosts(); !contains(hosts, "localhost") {
		t.Fatalf("default bind: want loopback hosts, got %v", hosts)
	}

	t.Setenv("PERAPERA_HOST", "0.0.0.0")
	if hosts := originAllowedHosts(); hosts == nil || !contains(hosts, "localhost") {
		t.Fatalf("wildcard bind: want loopback names, got %v", hosts)
	}

	t.Setenv("PERAPERA_ALLOWED_HOSTS", "perapera.lan:8080")
	hosts = originAllowedHosts()
	if !contains(hosts, "perapera.lan") || !contains(hosts, "localhost") {
		t.Fatalf("extras: want perapera.lan and localhost in %v", hosts)
	}

	t.Setenv("PERAPERA_HOST", "192.168.1.5")
	t.Setenv("PERAPERA_ALLOWED_HOSTS", "")
	if hosts := originAllowedHosts(); !contains(hosts, "192.168.1.5") || !contains(hosts, "localhost") {
		t.Fatalf("LAN bind: want the bind address and loopback names, got %v", hosts)
	}
}

// TestWildcardBindRejectsDNSRebindingHost keeps the passwordless check active on the shipped
// container configuration (PERAPERA_HOST=0.0.0.0): IP-literal access works, DNS names do not.
func TestWildcardBindRejectsDNSRebindingHost(t *testing.T) {
	t.Setenv("PERAPERA_HOST", "0.0.0.0")
	t.Setenv("PERAPERA_ALLOWED_HOSTS", "")
	s := &Server{allowedHosts: originAllowedHosts()}
	for host, want := range map[string]bool{
		"localhost:8080":    true,
		"192.168.1.5:8080":  true,
		"perapera.lan:8080": false,
		"evil.example:8080": false,
	} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		if got := s.hostAllowed(req); got != want {
			t.Fatalf("host %q: want allowed=%v, got %v", host, want, got)
		}
	}
}

// TestSessionToken verifies issuing and validating signed cookies: valid tokens pass,
// while tampered, expired, and garbage values are rejected.
func TestSessionToken(t *testing.T) {
	s := &Server{sessionKey: []byte("test-key")}
	valid := s.sessionToken(time.Now().Add(time.Hour).Unix())
	if !s.validSession(valid) {
		t.Fatal("valid token rejected")
	}
	if s.validSession(valid + "ff") {
		t.Fatal("tampered token accepted")
	}
	if s.validSession(s.sessionToken(time.Now().Add(-time.Minute).Unix())) {
		t.Fatal("expired token accepted")
	}
	if s.validSession("not-a-token") {
		t.Fatal("garbage token accepted")
	}
}

func TestSessionKeyPersistsAcrossRestart(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	s1 := New(db)
	s2 := New(db)
	token := s1.sessionToken(time.Now().Add(time.Hour).Unix())
	if !s2.validSession(token) {
		t.Fatal("token issued before restart rejected after restart")
	}
}

// TestAuthMiddleware verifies the auth middleware: pages get 302, APIs get 401, a valid
// cookie passes, and unconfigured credentials bypass auth entirely.
func TestAuthMiddleware(t *testing.T) {
	s := &Server{username: "u", password: "p", sessionKey: []byte("k")}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	h := s.auth(next)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("page without cookie: want 302, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/accounts", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("api without cookie: want 401, got %d", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: "perapera_session", Value: s.sessionToken(time.Now().Add(time.Hour).Unix())})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("with valid cookie: want 200, got %d", rec.Code)
	}

	open := &Server{sessionKey: []byte("k")}
	rec = httptest.NewRecorder()
	open.auth(next).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("no credentials configured: want bypass 200, got %d", rec.Code)
	}
}

// TestHandleLoginPost verifies that correct credentials issue a signed cookie and redirect
// home, while wrong credentials return to the login page.
func TestHandleLoginPost(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	s := &Server{username: "u", password: "p", sessionKey: []byte("k"), db: db}

	post := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
		req.Header.Set("content-type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		s.handleLoginPost(rec, req)
		return rec
	}

	rec := post("username=u&password=p")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("valid login: want 303 -> /, got %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "perapera_session" || cookies[0].Value == "" || cookies[0].Value == "ok" {
		t.Fatalf("valid login: unexpected cookie %+v", cookies)
	}

	rec = post("username=u&password=wrong")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?error=1" {
		t.Fatalf("bad login: want 303 -> /login?error=1, got %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
}

// TestLoginSucceedsWhileLockedOut guards against an unauthenticated lockout denial of service:
// failed attempts may throttle further wrong guesses, but the correct password must always work.
func TestLoginSucceedsWhileLockedOut(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	s := &Server{username: "u", password: "p", sessionKey: []byte("k"), db: db}
	for i := 0; i < 3; i++ {
		s.loginMarkResult(false)
	}
	if !s.loginLocked() {
		t.Fatal("expected lock after repeated failures")
	}

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=u&password=p"))
	req.Header.Set("content-type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleLoginPost(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("correct login while locked: want 303 -> /, got %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 1 || cookies[0].Name != "perapera_session" {
		t.Fatalf("correct login while locked: no session cookie %+v", cookies)
	}
	if s.loginLocked() {
		t.Fatal("successful login did not clear the lock")
	}
}

// TestLoginLockoutRejectsWrongPassword verifies the lock still throttles wrong guesses and that
// an attempt during the lock does not extend it.
func TestLoginLockoutRejectsWrongPassword(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	s := &Server{username: "u", password: "p", sessionKey: []byte("k"), db: db}
	for i := 0; i < 3; i++ {
		s.loginMarkResult(false)
	}
	s.loginMu.Lock()
	until := s.loginLockUntil
	s.loginMu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader("username=u&password=wrong"))
	req.Header.Set("content-type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.handleLoginPost(rec, req)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?error=1" {
		t.Fatalf("wrong login while locked: want 303 -> /login?error=1, got %d -> %q", rec.Code, rec.Header().Get("Location"))
	}
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if !s.loginLockUntil.Equal(until) {
		t.Fatalf("attempt during lock changed lock deadline: %s -> %s", until, s.loginLockUntil)
	}
}

// TestLoginBackoffStaysCapped ensures long failure streaks cannot make the lock duration
// zero, negative, or longer than 1 minute. The old implementation used 1<<n * time.Second;
// overflow broke the cap comparison and scripts could keep brute-forcing.
func TestLoginBackoffStaysCapped(t *testing.T) {
	s := &Server{}
	for i := 0; i < 80; i++ {
		s.loginMarkResult(false)
		if i < 2 {
			if s.loginLocked() {
				t.Fatalf("after %d failures: locked too early", i+1)
			}
			continue
		}
		if !s.loginLocked() {
			t.Fatalf("after %d failures: lock inactive", i+1)
		}
		s.loginMu.Lock()
		until := s.loginLockUntil
		s.loginMu.Unlock()
		if d := time.Until(until); d <= 0 || d > maxLoginBackoff+time.Second {
			t.Fatalf("after %d failures: backoff %s outside (0, %s]", i+1, d, maxLoginBackoff)
		}
	}
	s.loginMarkResult(true)
	if s.loginLocked() {
		t.Fatal("successful login did not clear the lock")
	}
}

func TestSessionInvalidatedByCredentialChange(t *testing.T) {
	before := &Server{username: "u", password: "p", sessionKey: []byte("k")}
	token := before.sessionToken(time.Now().Add(time.Hour).Unix())
	if !before.validSession(token) {
		t.Fatal("token rejected by issuing server")
	}
	for _, after := range []*Server{
		{username: "u", password: "p2", sessionKey: []byte("k")},
		{username: "u2", password: "p", sessionKey: []byte("k")},
	} {
		if after.validSession(token) {
			t.Fatalf("token still valid after credential change to %q/%q", after.username, after.password)
		}
	}
}
