package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
)

func newBenchServer(b *testing.B) (*Server, http.Handler) {
	b.Helper()
	db, err := store.Open(filepath.Join(b.TempDir(), "web.db"))
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { db.Close() })
	s := New(db)
	// Benchmarks use httptest's synthetic Host; host allow-list enforcement is covered in auth_test.go.
	s.allowedHosts = nil
	b.Cleanup(s.Close)
	return s, s.Handler()
}

func BenchmarkServeAppPage(b *testing.B) {
	_, h := newBenchServer(b)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	b.ResetTimer()
	for b.Loop() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
	}
}

func BenchmarkServeLoginPage(b *testing.B) {
	_, h := newBenchServer(b)
	req := httptest.NewRequest(http.MethodGet, "/login", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	b.ResetTimer()
	for b.Loop() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
	}
}

func BenchmarkServeStaticStyleCSS(b *testing.B) {
	_, h := newBenchServer(b)
	req := httptest.NewRequest(http.MethodGet, "/style.css?v="+assetVersion("style.css"), nil)
	req.Header.Set("Accept-Encoding", "gzip")
	b.ResetTimer()
	for b.Loop() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
	}
}

func BenchmarkServeLoginQR(b *testing.B) {
	s, h := newBenchServer(b)
	s.logins.mu.Lock()
	s.logins.sessions["bench-qr"] = &loginSession{
		confirmURL: "https://open.weixin.qq.com/connect/confirm?uuid=bench1234567890",
		status:     "pending",
		createdAt:  time.Now(),
	}
	s.logins.mu.Unlock()
	req := httptest.NewRequest(http.MethodGet, "/api/login/bench-qr/qr.png", nil)
	b.ResetTimer()
	for b.Loop() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			b.Fatalf("status=%d", rec.Code)
		}
	}
}

func BenchmarkWaitQRWakeup(b *testing.B) {
	s, _ := newBenchServer(b)
	b.ResetTimer()
	for b.Loop() {
		id := "wqr"
		s.logins.mu.Lock()
		s.logins.sessions[id] = &loginSession{
			status:    "pending",
			createdAt: time.Now(),
		}
		s.logins.mu.Unlock()
		go func() {
			time.Sleep(50 * time.Microsecond)
			s.logins.setConfirmURL(id, "https://example.com/qr")
		}()
		if err := s.logins.waitQR(context.Background(), id, 2*time.Second); err != nil {
			b.Fatal(err)
		}
	}
}
