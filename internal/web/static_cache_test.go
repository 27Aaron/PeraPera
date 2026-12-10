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

func TestVersionedStaticCache(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	s := New(db)
	s.username, s.password = "u", "p"
	h := s.Handler()
	wantCache := "public, max-age=31536000, immutable"
	authed := func(path string) *http.Request {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: "perapera_session", Value: s.sessionToken(time.Now().Add(time.Hour).Unix())})
		return req
	}

	names := []string{"font.css", "style.css", "app.js", "favicon.webp"}
	for _, name := range names {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, authed("/"+name+"?v="+assetVersion(name)))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", name, rec.Code)
		}
		if got := rec.Header().Get("cache-control"); got != wantCache {
			t.Fatalf("%s cache-control: want %q, got %q", name, wantCache, got)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("%s: empty body", name)
		}
	}

	for _, path := range []string{"/font.css", "/font.css?v=0.0.0", "/style.css", "/app.js", "/favicon.webp"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, authed(path))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: want 200, got %d", path, rec.Code)
		}
		if got := rec.Header().Get("cache-control"); got != "no-store" {
			t.Fatalf("%s cache-control: want no-store, got %q", path, got)
		}
	}

	// Styles and scripts still require login. The font stylesheet must be available to the
	// login page and must not be blocked.
	for _, name := range []string{"style.css", "app.js"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+name+"?v="+assetVersion(name), nil))
		if rec.Code != http.StatusFound {
			t.Fatalf("%s without cookie: want 302, got %d", name, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/font.css?v="+assetVersion("font.css"), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("font.css without cookie: want 200, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusFound {
		t.Fatalf("home without cookie: want 302, got %d", rec.Code)
	}

	home := httptest.NewRecorder()
	h.ServeHTTP(home, authed("/"))
	if home.Code != http.StatusOK {
		t.Fatalf("home: want 200, got %d", home.Code)
	}
	if got := home.Header().Get("cache-control"); got != "no-store" {
		t.Fatalf("home cache-control: want no-store, got %q", got)
	}
	for _, name := range names {
		if !strings.Contains(home.Body.String(), `"/`+name+`?v=`+assetVersion(name)+`"`) {
			t.Fatalf("home: missing versioned %s", name)
		}
	}

	login := httptest.NewRecorder()
	h.ServeHTTP(login, httptest.NewRequest(http.MethodGet, "/login", nil))
	if login.Code != http.StatusOK {
		t.Fatalf("login: want 200, got %d", login.Code)
	}
	if got := login.Header().Get("cache-control"); got != "no-store" {
		t.Fatalf("login cache-control: want no-store, got %q", got)
	}
	for _, name := range []string{"font.css", "favicon.webp"} {
		if !strings.Contains(login.Body.String(), `"/`+name+`?v=`+assetVersion(name)+`"`) {
			t.Fatalf("login: missing versioned %s", name)
		}
	}
}

// Static URLs are fingerprinted by content, not by app version:
// after editing app.js locally, the fingerprint changes and a refresh fetches the new
// code instead of being blocked by the old cache.
func TestAssetVersionFollowsContent(t *testing.T) {
	for _, name := range []string{"font.css", "style.css", "app.js", "favicon.webp"} {
		v := assetVersion(name)
		if v == "" {
			t.Fatalf("%s: empty asset version", name)
		}
		if v != assetVersion(name) {
			t.Fatalf("%s: asset version not stable", name)
		}
	}
	if assetVersion("app.js") == assetVersion("style.css") {
		t.Fatal("app.js and style.css share an asset version")
	}
}
