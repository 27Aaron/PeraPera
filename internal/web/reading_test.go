package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

func TestStartFarmStopsWhenInitialStateCannotBeSaved(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	db.Close()

	s := &Server{db: db, ctx: context.Background(), farms: map[string]*farmSessionHandle{}}
	err = s.startFarm("v1", upstream.FarmTask{BookID: "book", Total: 2}, &upstream.Credentials{Vid: "v1"})
	if err == nil {
		t.Fatal("startFarm succeeded despite state persistence failure")
	}
	if s.farmRunning("v1") {
		t.Fatal("failed task remained marked as running")
	}
}

// TestReadingConfigValidation verifies RunAt zero-padding validation, rejection of book IDs
// containing separators, and automatic deduplication.
func TestReadingConfigValidation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := store.Save(db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	s := &Server{db: db, farms: map[string]*farmSessionHandle{}}

	post := func(body string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/accounts/v1/reading", strings.NewReader(body))
		req.Header.Set("content-type", "application/json")
		req.SetPathValue("vid", "v1")
		rec := httptest.NewRecorder()
		s.handleReadingConfig(rec, req)
		return rec.Code
	}

	if post(`{"enabled":true,"book_ids":["b1"],"minutes":30,"run_at":"3:00"}`) != http.StatusBadRequest {
		t.Fatal("non-padded run_at: want 400")
	}
	if post(`{"enabled":true,"book_ids":["a,b"],"minutes":30,"run_at":"03:00"}`) != http.StatusBadRequest {
		t.Fatal("book id containing comma: want 400")
	}
	if post(`{"enabled":true,"book_ids":["b1","b1","b2"],"minutes":30,"run_at":"03:00"}`) != http.StatusOK {
		t.Fatal("valid config: want 200")
	}
	cfg, err := store.GetReadingConfig(db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if want := []string{"b1", "b2"}; !reflect.DeepEqual(cfg.BookIDs, want) {
		t.Fatalf("book_ids = %v, want %v", cfg.BookIDs, want)
	}
	// An empty book list is valid: leaving it empty means "pick a random book from the shelf
	// each day"; save and read back to verify.
	if post(`{"enabled":true,"book_ids":[],"minutes":30,"run_at":"03:00"}`) != http.StatusOK {
		t.Fatal("empty book_ids: want 200")
	}
	cfg, err = store.GetReadingConfig(db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if len(cfg.BookIDs) != 0 {
		t.Fatalf("empty book_ids saved as %v, want empty", cfg.BookIDs)
	}
}

// newReadingServer builds a minimal Server that calls the scheduler directly: temp DB +
// stubbed upstream API, same pattern as newChallengeServer, plus the ctx and farms required
// by tickFarm/startFarm.
func newReadingServer(t *testing.T, transport stubTransport) *Server {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	if err := store.Save(db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev", AccessToken: "tok"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	client := upstream.NewClient()
	client.HTTP.Transport = transport
	return &Server{db: db, client: client, ctx: context.Background(), farms: map[string]*farmSessionHandle{}}
}

// weeklyStubBody builds a weekReadDaysDetail stub response with seconds recorded for today
// (per the run calendar).
func weeklyStubBody(t *testing.T, seconds int) string {
	t.Helper()
	days := make([]int, 7)
	days[(int(time.Now().Weekday())+6)%7] = seconds
	b, err := json.Marshal(map[string]any{"weekReadDaysDetail": map[string]any{"readDays": days}})
	if err != nil {
		t.Fatalf("marshal stub: %v", err)
	}
	return string(b)
}

// TestReadingSkipIfReadSetting verifies the "skip if already read today" switch: defaults to
// on when unset, only an explicit POST value overrides it, and older clients that omit the
// field leave the stored value untouched.
func TestReadingSkipIfReadSetting(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	if err := store.Save(db, &store.Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	s := &Server{db: db, farms: map[string]*farmSessionHandle{}}

	post := func(body string) int {
		req := httptest.NewRequest(http.MethodPost, "/api/accounts/v1/reading", strings.NewReader(body))
		req.Header.Set("content-type", "application/json")
		req.SetPathValue("vid", "v1")
		rec := httptest.NewRecorder()
		s.handleReadingConfig(rec, req)
		return rec.Code
	}
	get := func() bool {
		req := httptest.NewRequest(http.MethodGet, "/api/accounts/v1/reading", nil)
		req.SetPathValue("vid", "v1")
		rec := httptest.NewRecorder()
		s.handleReadingConfig(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET status = %d", rec.Code)
		}
		var out struct {
			SkipIfRead bool `json:"skip_if_read"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return out.SkipIfRead
	}

	if !get() {
		t.Fatal("fresh config: skip_if_read should default to true")
	}
	if post(`{"enabled":true,"book_ids":["b1"],"minutes":30,"run_at":"03:00","skip_if_read":false}`) != http.StatusOK {
		t.Fatal("save skip=false: want 200")
	}
	if get() {
		t.Fatal("skip_if_read should be false after save")
	}
	if post(`{"enabled":true,"book_ids":["b1"],"minutes":30,"run_at":"03:00"}`) != http.StatusOK {
		t.Fatal("save without field: want 200")
	}
	if get() {
		t.Fatal("save without skip_if_read must not touch stored value")
	}
	if post(`{"enabled":true,"book_ids":["b1"],"minutes":30,"run_at":"03:00","skip_if_read":true}`) != http.StatusOK {
		t.Fatal("save skip=true: want 200")
	}
	if !get() {
		t.Fatal("skip_if_read should be true after re-save")
	}
}

// TestTickFarmSkipsWhenAlreadyRead verifies the already-read-today check: when 10 minutes
// have been recorded today (above the 1-minute threshold), skip at the scheduled time, mark
// the day handled, and do not start a session (issue #134).
func TestTickFarmSkipsWhenAlreadyRead(t *testing.T) {
	weeklyCalls := 0
	s := newReadingServer(t, stubTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/weekly/exchange" {
			t.Errorf("unexpected upstream call: %s", r.URL.Path)
			return stubResp(http.StatusInternalServerError, "{}"), nil
		}
		weeklyCalls++
		return stubResp(http.StatusOK, weeklyStubBody(t, 600)), nil
	}))
	if err := store.SaveReadingConfig(s.db, &store.ReadingConfig{Vid: "v1", Enabled: true, BookIDs: []string{"b1"}, Minutes: 30, RunAt: "00:00"}); err != nil {
		t.Fatalf("SaveReadingConfig: %v", err)
	}
	s.tickFarm(context.Background())
	if weeklyCalls != 1 {
		t.Fatalf("weekly/exchange calls = %d, want 1", weeklyCalls)
	}
	cfg, err := store.GetReadingConfig(s.db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if cfg.LastRunDate != time.Now().Format("2006-01-02") || !strings.Contains(cfg.LastStatus, "跳过自动阅读") {
		t.Fatalf("run state = %s %q, want today marked with skip status", cfg.LastRunDate, cfg.LastStatus)
	}
	if s.farmRunning("v1") {
		t.Fatal("farm should not start when already read")
	}
}

// TestTickFarmBelowThresholdKeepsReading verifies the threshold: with only 30 seconds
// recorded today (<1 minute, matching the service's ">=1 minute of reading counts as a day"
// semantics), treat it as unread and start a session to top up as usual.
func TestTickFarmBelowThresholdKeepsReading(t *testing.T) {
	s := newReadingServer(t, stubTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/weekly/exchange" {
			return stubResp(http.StatusOK, weeklyStubBody(t, 30)), nil
		}
		// Reject the whole session chain (bridge/heartbeat): the assertion only cares that the
		// session started; later failures are irrelevant.
		return stubResp(http.StatusInternalServerError, "{}"), nil
	}))
	if err := store.SaveReadingConfig(s.db, &store.ReadingConfig{Vid: "v1", Enabled: true, BookIDs: []string{"b1"}, Minutes: 30, RunAt: "00:00"}); err != nil {
		t.Fatalf("SaveReadingConfig: %v", err)
	}
	s.tickFarm(context.Background())
	cfg, err := store.GetReadingConfig(s.db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if cfg.LastRunDate != time.Now().Format("2006-01-02") || !strings.Contains(cfg.LastStatus, "正在阅读") {
		t.Fatalf("run state = %s %q, want farm started today", cfg.LastRunDate, cfg.LastStatus)
	}
}

// TestTickFarmSkipDisabledRunsAnyway verifies the old behavior when the switch is off: run
// even if the account already read today.
func TestTickFarmSkipDisabledRunsAnyway(t *testing.T) {
	s := newReadingServer(t, stubTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/weekly/exchange" {
			return stubResp(http.StatusOK, weeklyStubBody(t, 600)), nil
		}
		return stubResp(http.StatusInternalServerError, "{}"), nil
	}))
	if err := store.SetSetting(s.db, readingSkipIfReadKey+"v1", "0"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if err := store.SaveReadingConfig(s.db, &store.ReadingConfig{Vid: "v1", Enabled: true, BookIDs: []string{"b1"}, Minutes: 30, RunAt: "00:00"}); err != nil {
		t.Fatalf("SaveReadingConfig: %v", err)
	}
	s.tickFarm(context.Background())
	cfg, err := store.GetReadingConfig(s.db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if !strings.Contains(cfg.LastStatus, "正在阅读") {
		t.Fatalf("status = %q, want farm started with skip disabled", cfg.LastStatus)
	}
}

// shelfStubBody is a shelf stub response with two readable books.
const shelfStubBody = `{"books":[{"bookId":"sb1","title":"书一"},{"bookId":"sb2","title":"书二"}]}`

// emptyBookListConfig stores a config with the scheduler enabled but no book list selected.
func emptyBookListConfig(t *testing.T, s *Server) {
	t.Helper()
	if err := store.SaveReadingConfig(s.db, &store.ReadingConfig{Vid: "v1", Enabled: true, BookIDs: []string{}, Minutes: 30, RunAt: "00:00"}); err != nil {
		t.Fatalf("SaveReadingConfig: %v", err)
	}
}

// TestTickFarmEmptyBookListPicksFromShelf verifies random shelf selection when no book list
// is set: fetch the shelf once at the scheduled time and start the session normally.
func TestTickFarmEmptyBookListPicksFromShelf(t *testing.T) {
	shelfCalls := 0
	s := newReadingServer(t, stubTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/weekly/exchange":
			// Nothing read today (0 seconds, below the threshold): proceed with scheduling.
			return stubResp(http.StatusOK, weeklyStubBody(t, 0)), nil
		case "/shelf/sync":
			shelfCalls++
			return stubResp(http.StatusOK, shelfStubBody), nil
		default:
			return stubResp(http.StatusInternalServerError, "{}"), nil
		}
	}))
	emptyBookListConfig(t, s)
	s.tickFarm(context.Background())
	if shelfCalls != 1 {
		t.Fatalf("shelf/sync calls = %d, want 1", shelfCalls)
	}
	cfg, err := store.GetReadingConfig(s.db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if cfg.LastRunDate != time.Now().Format("2006-01-02") || !strings.Contains(cfg.LastStatus, "正在阅读") {
		t.Fatalf("run state = %s %q, want farm started with a shelf book", cfg.LastRunDate, cfg.LastStatus)
	}
}

// TestTickFarmEmptyBookListShelfFailureSkipsDay verifies the fallback when the shelf fetch
// fails: mark the day handled and skip (persistent state, avoiding a failed request every 30
// seconds), so the next round does not fetch the shelf again.
func TestTickFarmEmptyBookListShelfFailureSkipsDay(t *testing.T) {
	shelfCalls := 0
	s := newReadingServer(t, stubTransport(func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/weekly/exchange":
			return stubResp(http.StatusOK, weeklyStubBody(t, 0)), nil
		case "/shelf/sync":
			shelfCalls++
			return stubResp(http.StatusInternalServerError, "{}"), nil
		default:
			return stubResp(http.StatusInternalServerError, "{}"), nil
		}
	}))
	emptyBookListConfig(t, s)
	s.tickFarm(context.Background())
	s.tickFarm(context.Background())
	if shelfCalls != 1 {
		t.Fatalf("shelf/sync calls = %d, want 1 (day marked after first failure)", shelfCalls)
	}
	cfg, err := store.GetReadingConfig(s.db, "v1")
	if err != nil {
		t.Fatalf("GetReadingConfig: %v", err)
	}
	if !strings.Contains(cfg.LastStatus, "书架获取失败") {
		t.Fatalf("status = %q, want shelf failure noted", cfg.LastStatus)
	}
	if s.farmRunning("v1") {
		t.Fatal("farm should not start when shelf fetch fails")
	}
}

func TestReadingRunEmptyBookListUsesShelf(t *testing.T) {
	s := newReadingServer(t, stubTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/shelf/sync" {
			return stubResp(http.StatusOK, shelfStubBody), nil
		}
		return stubResp(http.StatusInternalServerError, "{}"), nil
	}))
	emptyBookListConfig(t, s)
	req := httptest.NewRequest(http.MethodPost, "/api/accounts/v1/reading/run", nil)
	req.SetPathValue("vid", "v1")
	rec := httptest.NewRecorder()
	s.handleReadingRun(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s, want 200", rec.Code, rec.Body.String())
	}
	var out struct {
		Started bool `json:"started"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || !out.Started {
		t.Fatalf("body = %s, want started=true", rec.Body.String())
	}
}
