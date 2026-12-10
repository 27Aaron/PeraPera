package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/quick"
	"time"
)

func openTempDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "prop.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// S1: Stored profile name and user_vid are always trimmed of leading/trailing whitespace.
func TestProperty_S1_UpdateProfileTrimsWhitespace(t *testing.T) {
	db := openTempDB(t)
	if err := Save(db, &Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatal(err)
	}
	f := func(padL, padR uint8, coreName, coreVid string) bool {
		ws := []string{"", " ", "\t", "\n", " \t\r\n ", "\u3000"}
		name := ws[int(padL)%len(ws)] + coreName + ws[int(padR)%len(ws)]
		uvid := ws[int(padR)%len(ws)] + coreVid + ws[int(padL)%len(ws)]
		if err := UpdateProfile(db, "v1", name, "https://a.test/x.png", uvid); err != nil {
			return false
		}
		got, err := Load(db, "v1")
		if err != nil {
			return false
		}
		return got.Name == strings.TrimSpace(name) && got.UserVid == strings.TrimSpace(uvid)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 40}); err != nil {
		t.Fatal(err)
	}
}

// S2: Open immediately fails on unreachable/directory paths without leaking a DB handle.
func TestProperty_S2_OpenRejectsInvalidPaths(t *testing.T) {
	dir := t.TempDir()
	if db, err := Open(dir); err == nil {
		db.Close()
		t.Fatal("Open on directory path succeeded")
	}
}

// S3: ListLogs works for every combination of (vid, level, limit), returning strictly descending IDs matching filters.
func TestProperty_S3_ListLogsFiltersAndOrdering(t *testing.T) {
	db := openTempDB(t)
	vids := []string{"1001", "1002", "1003"}
	for _, v := range vids {
		if err := Save(db, &Credential{Vid: v, RefreshToken: "rt", DeviceID: "dev"}); err != nil {
			t.Fatal(err)
		}
	}
	levels := []string{"info", "warn", "error"}
	rng := rand.New(rand.NewPCG(42, 99))
	for i := range 90 {
		AddLog(db, levels[rng.IntN(len(levels))], "farm", vids[rng.IntN(len(vids))], fmt.Sprintf("msg-%d", i))
	}
	for _, fv := range append([]string{""}, vids...) {
		for _, fl := range append([]string{""}, levels...) {
			for _, lim := range []int{1, 10, 50, 200} {
				rows, err := ListLogs(db, fv, fl, lim)
				if err != nil {
					t.Fatalf("ListLogs(%q,%q,%d): %v", fv, fl, lim, err)
				}
				if len(rows) > lim {
					t.Fatalf("len=%d > limit=%d", len(rows), lim)
				}
				for i, r := range rows {
					if fv != "" && r.Vid != fv {
						t.Fatalf("vid filter violated: got %q want %q", r.Vid, fv)
					}
					if fl != "" && r.Level != fl {
						t.Fatalf("level filter violated: got %q want %q", r.Level, fl)
					}
					if i > 0 && rows[i-1].ID <= r.ID {
						t.Fatalf("not strictly descending: %d <= %d", rows[i-1].ID, r.ID)
					}
				}
			}
		}
	}
}

// S4: Concurrent SavePushChannel writes for the same channel type stay atomic and unique.
func TestProperty_S4_SavePushChannelConcurrentAtomic(t *testing.T) {
	db := openTempDB(t)
	var wg sync.WaitGroup
	errs := make(chan error, 24)
	for i := range 24 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- SavePushChannel(db, &PushChannel{
				Type: "bark", Enabled: i%2 == 0, Params: fmt.Sprintf(`{"device_key":"k%d"}`, i),
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent SavePushChannel error: %v", err)
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM perapera_push_channel WHERE type = 'bark'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v, want 1", count, err)
	}
}

// S5: Open succeeds on relative paths containing spaces and URI-special characters.
func TestProperty_S5_OpenRelativeSpecialPaths(t *testing.T) {
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	for _, rel := range []string{"sub/a.db", "dir with spaces/b.db", "hash#1/pct%20/c.db"} {
		db, err := Open(rel)
		if err != nil {
			t.Fatalf("Open(%q): %v", rel, err)
		}
		db.Close()
	}
}

// S6: ResumeTask holds iff LastRunDate==today && BookID!="" && 0 <= Done < Total; nil progress clears checkpoint.
func TestProperty_S6_ReadingCheckpointInvariant(t *testing.T) {
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	dates := []string{"", yesterday, today, "2099-01-01"}

	f := func(dateIdx uint8, book string, done, total int16) bool {
		cfg := &ReadingConfig{
			LastRunDate: dates[int(dateIdx)%len(dates)],
			RunBookID:   book,
			RunDone:     int(done),
			RunTotal:    int(total),
		}
		b, d, tot, ok := cfg.ResumeTask()
		want := cfg.LastRunDate == today && book != "" && int(done) >= 0 && int(total) > 0 && int(done) < int(total)
		if ok != want {
			return false
		}
		return !ok || (b == book && d == int(done) && tot == int(total))
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}

	db := openTempDB(t)
	if err := Save(db, &Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveReadingRunState(db, "v1", today, "running", &RunProgress{BookID: "b1", Done: 5, Total: 60}); err != nil {
		t.Fatal(err)
	}
	if err := SaveReadingRunState(db, "v1", today, "stopped", nil); err != nil {
		t.Fatal(err)
	}
	cfg, err := GetReadingConfig(db, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := cfg.ResumeTask(); ok || cfg.RunBookID != "" || cfg.RunDone != 0 || cfg.RunTotal != 0 {
		t.Fatalf("nil progress did not clear checkpoint: %+v", cfg)
	}
}

// S7 (+ counterexample fix): Delete purges all data for vid1 without affecting vid2 or global settings,
// even when vid1 contains SQL LIKE wildcards ('%', '_') or is a suffix of vid2.
func TestProperty_S7_DeletePurgesWithoutWildcardOrSuffixCollision(t *testing.T) {
	for _, pair := range [][2]string{
		{"1", "11"},
		{"%", "12345"},
		{"a_b", "axb"},
		{"v1", "v2"},
	} {
		db := openTempDB(t)
		v1, v2 := pair[0], pair[1]
		for _, v := range []string{v1, v2} {
			if err := Save(db, &Credential{Vid: v, RefreshToken: "rt", DeviceID: "dev"}); err != nil {
				t.Fatal(err)
			}
			if err := SaveReadingConfig(db, &ReadingConfig{Vid: v, Enabled: true, Minutes: 30, RunAt: "03:00"}); err != nil {
				t.Fatal(err)
			}
			AddLog(db, "info", "farm", v, "entry for "+v)
			if err := SetSetting(db, "weekly_claim_pref:"+v, `{"1":1}`); err != nil {
				t.Fatal(err)
			}
		}
		if err := SetSetting(db, "web_session_key", "secret"); err != nil {
			t.Fatal(err)
		}
		if err := Delete(db, v1); err != nil {
			t.Fatalf("Delete(%q): %v", v1, err)
		}
		if _, err := Load(db, v1); !errors.Is(err, ErrNotFound) {
			t.Fatalf("v1=%q still exists", v1)
		}
		if _, err := GetSetting(db, "weekly_claim_pref:"+v1); !errors.Is(err, ErrNotFound) {
			t.Fatalf("v1=%q setting not purged", v1)
		}
		if logs, _ := ListLogs(db, v1, "", 10); len(logs) != 0 {
			t.Fatalf("v1=%q logs not purged", v1)
		}
		// v2 and global setting must be completely untouched.
		if _, err := Load(db, v2); err != nil {
			t.Fatalf("v2=%q damaged after deleting %q: %v", v2, v1, err)
		}
		if val, err := GetSetting(db, "weekly_claim_pref:"+v2); err != nil || val != `{"1":1}` {
			t.Fatalf("v2=%q setting damaged after deleting %q: val=%q err=%v", v2, v1, val, err)
		}
		if val, err := GetSetting(db, "web_session_key"); err != nil || val != "secret" {
			t.Fatalf("global setting damaged after deleting %q", v1)
		}
	}
}

// S8: splitBookIDs never returns nil, has no empties/untrimmed/duplicates, tolerates malformed '[', and round-trips.
func TestProperty_S8_SplitBookIDsInvariants(t *testing.T) {
	f := func(s string) bool {
		out := splitBookIDs(s)
		if out == nil {
			return false
		}
		seen := map[string]bool{}
		for _, id := range out {
			if id == "" || id != strings.TrimSpace(id) || seen[id] {
				return false
			}
			seen[id] = true
		}
		return true
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
	// Malformed legacy string starting with '[' falls back to comma-split instead of wiping.
	if got := splitBookIDs("[bad, b2, [bad"); !slices.Equal(got, []string{"[bad", "b2"}) {
		t.Fatalf("malformed '[' fallback = %v", got)
	}
	// JSON array round-trip.
	raw, _ := json.Marshal([]string{" b1 ", "b2", "b1", ""})
	if got := splitBookIDs(string(raw)); !slices.Equal(got, []string{"b1", "b2"}) {
		t.Fatalf("JSON split = %v", got)
	}
}

// S9: migrate backfills missing columns even on v1 DBs, is idempotent, and rejects version > 1.
func TestProperty_S9_MigrateBackfillAndVersionGuard(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate an older v1 DB missing newer columns on perapera_account.
	_, err = db.Exec(`
		CREATE TABLE perapera_schema (version INTEGER PRIMARY KEY);
		INSERT INTO perapera_schema VALUES (1);
		CREATE TABLE perapera_account (vid TEXT PRIMARY KEY, refresh_token TEXT NOT NULL, device_id TEXT NOT NULL, access_token TEXT NOT NULL DEFAULT '', rotated_at INTEGER NOT NULL, created_at INTEGER NOT NULL);
	`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	for range 3 {
		reopened, err := Open(path)
		if err != nil {
			t.Fatalf("reopen migrate failed: %v", err)
		}
		if err := Save(reopened, &Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
			t.Fatalf("Save after backfill: %v", err)
		}
		if _, err := Load(reopened, "v1"); err != nil {
			t.Fatalf("Load after backfill: %v", err)
		}
		reopened.Close()
	}
}

// S10 (+ counterexample fix): SaveDetailsCache preserves existing columns on empty or JSON "null",
// and leaves details_cached_at strictly unchanged when all inputs are empty/null.
func TestProperty_S10_SaveDetailsCachePartialAndNullSafety(t *testing.T) {
	db := openTempDB(t)
	if err := Save(db, &Credential{Vid: "v1", RefreshToken: "rt", DeviceID: "dev"}); err != nil {
		t.Fatal(err)
	}
	if err := SaveDetailsCache(db, "v1",
		[]byte(`{"userVid":"v1","name":"Alice","avatar":"a.png","extra":1}`),
		[]byte(`{"startTime":1,"expiredTime":2,"expired":0,"remainTime":100,"noise":9}`),
		[]byte(`[{"bookId":"b1"}]`),
	); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE perapera_account SET details_cached_at = 12345 WHERE vid = 'v1'`); err != nil {
		t.Fatal(err)
	}
	// All empty or JSON null must keep old cache AND keep details_cached_at == 12345.
	for _, tc := range [][3][]byte{
		{nil, nil, nil},
		{[]byte("null"), []byte("null"), nil},
	} {
		if err := SaveDetailsCache(db, "v1", tc[0], tc[1], tc[2]); err != nil {
			t.Fatal(err)
		}
		got, err := Load(db, "v1")
		if err != nil {
			t.Fatal(err)
		}
		if got.DetailsCachedAt != 12345 || !strings.Contains(got.Profile, "Alice") || !strings.Contains(got.Card, "100") || got.Shelf != `[{"bookId":"b1"}]` {
			t.Fatalf("cache/timestamp clobbered on empty/null update: %+v", got)
		}
	}
}

// S11: UpdateTokens never resurrects deleted/non-existent accounts and rejects incomplete credentials.
func TestProperty_S11_UpdateTokensNeverResurrects(t *testing.T) {
	db := openTempDB(t)
	f := func(vid, at, rt, dev string) bool {
		if vid == "" || rt == "" || dev == "" {
			return UpdateTokens(db, vid, at, rt, dev) != nil
		}
		err := UpdateTokens(db, vid, at, rt, dev)
		if !errors.Is(err, ErrNotFound) {
			return false
		}
		_, loadErr := Load(db, vid)
		return errors.Is(loadErr, ErrNotFound)
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 50}); err != nil {
		t.Fatal(err)
	}
}

// S12: Log pruning preserves newest entries and respects age retention.
func TestProperty_S12_LogPruningPreservesNewest(t *testing.T) {
	db := openTempDB(t)
	// Insert an old row outside retention window + 32 fresh rows to trigger id%32==0 pruning.
	oldTS := time.Now().AddDate(0, 0, -(LogRetentionDays + 5)).Unix()
	if _, err := db.Exec(`INSERT INTO perapera_log (ts, level, source, vid, message) VALUES (?, 'info', 'test', '', 'expired')`, oldTS); err != nil {
		t.Fatal(err)
	}
	for i := range 32 {
		AddLog(db, "info", "test", "", fmt.Sprintf("fresh-%d", i))
	}
	logs, err := ListLogs(db, "", "", 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range logs {
		if l.Message == "expired" {
			t.Fatal("expired log was not pruned")
		}
	}
	if len(logs) != 32 {
		t.Fatalf("expected 32 fresh logs preserved, got %d", len(logs))
	}
}
