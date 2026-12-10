package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
)

const (
	webSessionTTL     = 7 * 24 * time.Hour
	sessionKeySetting = "web_session_key"
	maxLoginBackoff   = time.Minute
)

// originAllowedHosts returns the named Host values accepted when the console has no password.
// Loopback names and IP-literal Hosts are always accepted (see hostAllowed); this list adds a
// concrete bind address and the operator's PERAPERA_ALLOWED_HOSTS. It never returns nil, so the
// check stays on for wildcard and LAN binds where DNS rebinding is still a browser threat.
func originAllowedHosts() []string {
	hosts := []string{"localhost", "127.0.0.1", "::1"}
	if bind := normalizeHost(os.Getenv("PERAPERA_HOST")); bind != "" && bind != "0.0.0.0" && bind != "::" {
		hosts = append(hosts, bind)
	}
	for _, h := range strings.Split(os.Getenv("PERAPERA_ALLOWED_HOSTS"), ",") {
		if h = normalizeHost(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// normalizeHost lowercases a hostname and drops a port, brackets, and a trailing root dot.
func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	} else if strings.HasPrefix(h, "[") && strings.HasSuffix(h, "]") {
		h = h[1 : len(h)-1]
	}
	return strings.TrimSuffix(h, ".")
}

// hostAllowed decides whether a passwordless request came from a name this console owns.
// An IP-literal Host cannot be a DNS-rebinding origin (the browser dials that address, not a
// name the attacker re-points), so LAN access by IP keeps working; DNS names must be listed.
func (s *Server) hostAllowed(r *http.Request) bool {
	if s.allowedHosts == nil {
		return true // check disabled (tests and callers that do not configure a Server)
	}
	h := normalizeHost(r.Host)
	if h == "" {
		return false
	}
	if net.ParseIP(h) != nil {
		return true
	}
	for _, allowed := range s.allowedHosts {
		if h == allowed {
			return true
		}
	}
	return false
}

func loadOrCreateSessionKey(db *sql.DB) (string, error) {
	key, err := store.GetSetting(db, sessionKeySetting)
	if !errors.Is(err, store.ErrNotFound) {
		return key, err
	}
	if key, err = newSessionID(); err != nil {
		return "", err
	}
	return key, store.SetSetting(db, sessionKeySetting, key)
}

func (s *Server) authEnabled() bool {
	return s.username != "" && s.password != ""
}

// sessionToken binds expiry and current credentials into the HMAC so rotating credentials
// immediately invalidates previously issued cookies.
func (s *Server) sessionToken(expires int64) string {
	stamp := strconv.FormatInt(expires, 10)
	mac := hmac.New(sha256.New, s.sessionKey)
	mac.Write([]byte(stamp + "\x00" + s.username + "\x00" + s.password))
	return stamp + "." + hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) validSession(token string) bool {
	stamp, _, ok := strings.Cut(token, ".")
	expires, err := strconv.ParseInt(stamp, 10, 64)
	return ok && err == nil && expires > time.Now().Unix() && hmac.Equal([]byte(token), []byte(s.sessionToken(expires)))
}

func (s *Server) loginLocked() bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	return s.loginFailures >= 3 && time.Now().Before(s.loginLockUntil)
}

func (s *Server) loginMarkResult(ok bool) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	s.loginMarkLocked(ok)
}

func (s *Server) loginMarkLocked(ok bool) {
	if ok {
		s.loginFailures = 0
		s.loginLockUntil = time.Time{}
		return
	}
	s.loginFailures++
	if s.loginFailures < 3 {
		return
	}
	wait := 5 * time.Second
	for i := 3; i < s.loginFailures && wait < maxLoginBackoff; i++ {
		wait *= 2
	}
	s.loginLockUntil = time.Now().Add(min(wait, maxLoginBackoff))
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.authEnabled() {
			// Passwordless mode has no credential check, so a page on an attacker-controlled
			// DNS name that resolves to this loopback listener could otherwise read every
			// account and setting. Reject Host headers the console was not configured for.
			if !s.hostAllowed(r) {
				writeErr(w, http.StatusForbidden, errors.New("不受信任的 Host 请求头"))
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/login", "/favicon.webp", "/font.css", "/healthz", "/readyz":
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie("perapera_session")
		if err != nil || !s.validSession(c.Value) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeErr(w, http.StatusUnauthorized, errors.New("登录已过期，请重新登录"))
			} else {
				http.Redirect(w, r, "/login", http.StatusFound)
			}
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleLoginPost(w http.ResponseWriter, r *http.Request) {
	formOK := r.ParseForm() == nil
	user, pass := r.Form.Get("username"), r.Form.Get("password")

	// Verify the credentials before consulting the lockout: an unauthenticated attacker who
	// deliberately fails logins can then delay only wrong attempts, never the owner's correct
	// password. Checking the lock first let anyone lock the console out indefinitely.
	ok := formOK && s.authEnabled() &&
		subtle.ConstantTimeCompare([]byte(user), []byte(s.username)) == 1 &&
		subtle.ConstantTimeCompare([]byte(pass), []byte(s.password)) == 1

	// Atomically check lock state and record the attempt under one mutex hold (no brute-force TOCTOU).
	s.loginMu.Lock()
	if ok {
		s.loginMarkLocked(true)
		s.loginMu.Unlock()
		expires := time.Now().Add(webSessionTTL)
		secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
		http.SetCookie(w, &http.Cookie{
			Name: "perapera_session", Value: s.sessionToken(expires.Unix()),
			Path: "/", HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
			Expires: expires, MaxAge: int(webSessionTTL.Seconds()),
		})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	if s.loginFailures >= 3 && time.Now().Before(s.loginLockUntil) {
		s.loginMu.Unlock()
		// Deliberately no log write here: an unauthenticated flood during the lock would
		// rotate genuine events out of the capped log table.
		http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		return
	}
	s.loginMarkLocked(false)
	locked := s.loginFailures >= 3
	s.loginMu.Unlock()

	if locked {
		store.AddLog(s.db, "warn", "auth", "", "Web 登录失败:失败次数过多已临时锁定,请稍后再试")
	} else {
		store.AddLog(s.db, "warn", "auth", "", "Web 登录失败")
	}
	http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
}
