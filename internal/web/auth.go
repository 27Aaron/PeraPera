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

const (
	webSessionTTL     = 7 * 24 * time.Hour
	sessionKeySetting = "web_session_key"
	maxLoginBackoff   = time.Minute
)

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

	// Atomically check lock state and record the attempt under one mutex hold (no brute-force TOCTOU).
	s.loginMu.Lock()
	if s.loginFailures >= 3 && time.Now().Before(s.loginLockUntil) {
		s.loginMu.Unlock()
		store.AddLog(s.db, "warn", "auth", "", "Web 登录失败:失败次数过多已临时锁定,请稍后再试")
		http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
		return
	}
	ok := formOK && s.authEnabled() &&
		subtle.ConstantTimeCompare([]byte(user), []byte(s.username)) == 1 &&
		subtle.ConstantTimeCompare([]byte(pass), []byte(s.password)) == 1
	s.loginMarkLocked(ok)
	s.loginMu.Unlock()

	if ok {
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
	store.AddLog(s.db, "warn", "auth", "", "Web 登录失败")
	http.Redirect(w, r, "/login?error=1", http.StatusSeeOther)
}
