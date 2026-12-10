// Persistence for reading configs: a per-account reading-session config plus the latest run state.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// ReadingConfig is the reading challenge config for a single account.
type ReadingConfig struct {
	Vid         string   `json:"vid"`
	Enabled     bool     `json:"enabled"`
	BookIDs     []string `json:"book_ids"`
	Minutes     int      `json:"minutes"`
	RunAt       string   `json:"run_at"`        // Daily run time HH:MM (local time zone)
	LastRunDate string   `json:"last_run_date"` // Date YYYY-MM-DD that the last run belongs to (for daily deduplication)
	LastRunAt   int64    `json:"last_run_at"`   // Start time of the last run
	LastStatus  string   `json:"last_status"`   // Description of the last run result
	// Resume checkpoint: continue from here after the day's session is stopped or interrupted.
	RunBookID string `json:"run_book_id"`
	RunDone   int    `json:"run_done"`
	RunTotal  int    `json:"run_total"`
}

const readingSchema = `
CREATE TABLE IF NOT EXISTS perapera_config (
  vid           TEXT PRIMARY KEY REFERENCES perapera_account(vid) ON DELETE CASCADE,
  enabled       INTEGER NOT NULL DEFAULT 0,
  book_ids      TEXT NOT NULL DEFAULT '',
  minutes       INTEGER NOT NULL DEFAULT 30,
  run_at        TEXT NOT NULL DEFAULT '03:00',
  last_run_date TEXT NOT NULL DEFAULT '',
  last_run_at   INTEGER NOT NULL DEFAULT 0,
  last_status   TEXT NOT NULL DEFAULT '',
  run_book_id   TEXT NOT NULL DEFAULT '',
  run_done      INTEGER NOT NULL DEFAULT 0,
  run_total     INTEGER NOT NULL DEFAULT 0
);`

const readingIndexes = `
CREATE INDEX IF NOT EXISTS idx_perapera_config_enabled
ON perapera_config(enabled);
`

// DefaultReadingConfig returns the default config (disabled, 30 minutes, 03:00).
func DefaultReadingConfig(vid string) *ReadingConfig {
	return &ReadingConfig{
		Vid:     vid,
		Enabled: false,
		BookIDs: []string{},
		Minutes: 30,
		RunAt:   "03:00",
	}
}

const readingCols = `vid, enabled, book_ids, minutes, run_at, last_run_date, last_run_at, last_status,
	run_book_id, run_done, run_total`

func scanReadingConfig(scan func(...any) error) (*ReadingConfig, error) {
	cfg := &ReadingConfig{}
	var enabled int
	var bookIDs string
	if err := scan(&cfg.Vid, &enabled, &bookIDs, &cfg.Minutes, &cfg.RunAt, &cfg.LastRunDate, &cfg.LastRunAt, &cfg.LastStatus,
		&cfg.RunBookID, &cfg.RunDone, &cfg.RunTotal); err != nil {
		return nil, err
	}
	cfg.Enabled = enabled != 0
	cfg.BookIDs = splitBookIDs(bookIDs)
	return cfg, nil
}

// GetReadingConfig returns defaults when there is no record.
func GetReadingConfig(db *sql.DB, vid string) (*ReadingConfig, error) {
	cfg, err := scanReadingConfig(db.QueryRow(`SELECT `+readingCols+` FROM perapera_config WHERE vid = ?`, vid).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultReadingConfig(vid), nil
	}
	return cfg, err
}

// SaveReadingConfig UPSERTs the config and leaves the latest run state untouched.
func SaveReadingConfig(db *sql.DB, cfg *ReadingConfig) error {
	if cfg.Vid == "" {
		return errors.New("vid 不能为空")
	}
	if cfg.Minutes <= 0 {
		cfg.Minutes = 30
	}
	if cfg.RunAt == "" {
		cfg.RunAt = "03:00"
	}
	_, err := db.Exec(`
		INSERT INTO perapera_config (vid, enabled, book_ids, minutes, run_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(vid) DO UPDATE SET
			enabled = excluded.enabled,
			book_ids = excluded.book_ids,
			minutes = excluded.minutes,
			run_at = excluded.run_at`,
		cfg.Vid, cfg.Enabled, joinBookIDs(cfg.BookIDs), cfg.Minutes, cfg.RunAt)
	return err
}

// ListEnabledReadingConfigs lists all accounts with the reading challenge enabled for the
// scheduler to scan.
func ListEnabledReadingConfigs(db *sql.DB) ([]*ReadingConfig, error) {
	rows, err := db.Query(`SELECT ` + readingCols + ` FROM perapera_config WHERE enabled = 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*ReadingConfig{}
	for rows.Next() {
		cfg, err := scanReadingConfig(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

// RunProgress is a reading session checkpoint used to resume after an interruption.
type RunProgress struct {
	BookID string
	Done   int
	Total  int
}

// SaveReadingRunState records the run date and result; when progress is non-nil it also
// stores the checkpoint.
func SaveReadingRunState(db *sql.DB, vid, runDate, status string, progress *RunProgress) error {
	now := time.Now().Unix()
	if progress != nil {
		_, err := db.Exec(`
			INSERT INTO perapera_config (vid, enabled, book_ids, minutes, run_at, last_run_date, last_run_at, last_status, run_book_id, run_done, run_total)
			VALUES (?, 0, '', 30, '03:00', ?, ?, ?, ?, ?, ?)
			ON CONFLICT(vid) DO UPDATE SET
				last_run_date = excluded.last_run_date,
				last_run_at = excluded.last_run_at,
				last_status = excluded.last_status,
				run_book_id = excluded.run_book_id,
				run_done = excluded.run_done,
				run_total = excluded.run_total`,
			vid, runDate, now, status, progress.BookID, progress.Done, progress.Total)
		return err
	}
	_, err := db.Exec(`
		INSERT INTO perapera_config (vid, enabled, book_ids, minutes, run_at, last_run_date, last_run_at, last_status)
		VALUES (?, 0, '', 30, '03:00', ?, ?, ?)
		ON CONFLICT(vid) DO UPDATE SET
			last_run_date = excluded.last_run_date,
			last_run_at = excluded.last_run_at,
			last_status = excluded.last_status,
			run_book_id = '', run_done = 0, run_total = 0`,
		vid, runDate, now, status)
	return err
}

// ResumeTask returns resume parameters for today's unfinished session; ok is false when
// nothing can be resumed.
func (c *ReadingConfig) ResumeTask() (bookID string, done, total int, ok bool) {
	if c.LastRunDate != time.Now().Format("2006-01-02") || c.RunDone < 0 || c.RunTotal <= 0 || c.RunDone >= c.RunTotal || c.RunBookID == "" {
		return "", 0, 0, false
	}
	return c.RunBookID, c.RunDone, c.RunTotal, true
}

func splitBookIDs(s string) []string {
	var ids []string
	if strings.HasPrefix(strings.TrimSpace(s), "[") {
		// Older versions stored a JSON array; if parsing fails (e.g. a plain ID beginning with a
		// bracket), fall back to comma separation so no data is lost.
		if json.Unmarshal([]byte(s), &ids) != nil {
			ids = nil
		}
	}
	if ids == nil {
		ids = strings.Split(s, ",")
	}
	out := []string{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}

func joinBookIDs(ids []string) string { return strings.Join(ids, ",") }
