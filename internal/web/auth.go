package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
)

const webSessionTTL = 7 * 24 * time.Hour

// sessionKeySetting is the key for the session signing key in the perapera_setting table.
// The key persists across restarts, so restarting the process does not invalidate
// logged-in browsers; it lives in the same database as credentials (same trust domain), so
// swapping the database file invalidating all sessions is expected.
const sessionKeySetting = "web_session_key"

// loadOrCreateSessionKey returns the persisted session signing key, generating and storing one on first run.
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

// The session token signature also covers the current username and password: changing
// PERAPERA_USERNAME/PERAPERA_PASSWORD and restarting invalidates previously issued
// sessions immediately, without waiting 7 days for expiry.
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

// Login failure backoff: starting with the 3rd consecutive failure, delays grow
// exponentially (5s/10s/20s... capped at 1 minute) and reset on success. This is a
// single-user local tool; blocking scripted brute force is enough, so no per-IP tracking.
const maxLoginBackoff = time.Minute

func (s *Server) loginLocked() bool {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	return s.loginFailures >= 3 && time.Now().Before(s.loginLockUntil)
}

func (s *Server) loginMarkResult(ok bool) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if ok {
		s.loginFailures = 0
		s.loginLockUntil = time.Time{}
		return
	}
	s.loginFailures++
	if s.loginFailures < 3 {
		return
	}
	// The failure count itself is unbounded. Computing 1<<n * time.Second directly would
	// overflow to zero or a negative value; the cap comparison below does not hold for
	// non-positive values, which would disable the lock. Doubling step by step stops at
	// the cap instead.
	wait := 5 * time.Second
	for i := 3; i < s.loginFailures && wait < maxLoginBackoff; i++ {
		wait *= 2
	}
	if wait > maxLoginBackoff {
		wait = maxLoginBackoff
	}
	s.loginLockUntil = time.Now().Add(wait)
}

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The login page must render the JinKai font before a session exists, so the font stylesheet cannot be blocked behind login.
		if r.URL.Path == "/login" || r.URL.Path == "/favicon.webp" || r.URL.Path == "/font.css" || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || (s.username == "" && s.password == "") {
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
	if s.loginLocked() {
		store.AddLog(s.db, "warn", "auth", "", "Web 登录失败:失败次数过多已临时锁定,请稍后再试")
		http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		return
	}
	ok := r.ParseForm() == nil && s.username != "" && s.password != "" &&
		subtle.ConstantTimeCompare([]byte(r.Form.Get("username")), []byte(s.username)) == 1 &&
		subtle.ConstantTimeCompare([]byte(r.Form.Get("password")), []byte(s.password)) == 1
	s.loginMarkResult(ok)
	if ok {
		expires := time.Now().Add(webSessionTTL)
		http.SetCookie(w, &http.Cookie{Name: "perapera_session", Value: s.sessionToken(expires.Unix()), Path: "/", HttpOnly: true, Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode, Expires: expires, MaxAge: int(webSessionTTL.Seconds())})
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	store.AddLog(s.db, "warn", "auth", "", "Web 登录失败")
	http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
}
