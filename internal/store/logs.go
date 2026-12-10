// Persistence for run logs: keeps a rolling window of recent entries for the log page.
package store

import (
	"database/sql"
	"time"
)

// Two limits: age-based eviction plus a hard row cap as a fallback.
const (
	LogRetentionDays = 30
	LogMaxRows       = 20000
)

type LogEntry struct {
	ID      int64  `json:"id"`
	TS      int64  `json:"ts"`
	Level   string `json:"level"`
	Source  string `json:"source"`
	Vid     string `json:"vid"`
	Name    string `json:"name"` // Account nickname, joined from the account table at query time for display
	Message string `json:"message"`
}

const logsSchema = `
CREATE TABLE IF NOT EXISTS perapera_log (
  id      INTEGER PRIMARY KEY AUTOINCREMENT,
  ts      INTEGER NOT NULL,
  level   TEXT NOT NULL DEFAULT 'info',
  source  TEXT NOT NULL DEFAULT '',
  vid     TEXT NOT NULL DEFAULT '',
  message TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_perapera_log_ts ON perapera_log (ts DESC);
CREATE INDEX IF NOT EXISTS idx_perapera_log_vid_id ON perapera_log (vid, id DESC);
`

// AddLog writes one log entry on a best-effort basis; a failure does not affect the main flow.
func AddLog(db *sql.DB, level, source, vid, message string) {
	if message == "" {
		return
	}
	switch level {
	case "warn", "error":
	default:
		level = "info"
	}
	res, err := db.Exec(`
		INSERT INTO perapera_log (ts, level, source, vid, message)
		VALUES (?, ?, ?, ?, ?)`,
		time.Now().Unix(), level, source, vid, message)
	if err != nil {
		return
	}
	// Check eviction only every few inserts to avoid cleaning too often.
	if id, err := res.LastInsertId(); err == nil && id%32 == 0 {
		_, _ = db.Exec(`DELETE FROM perapera_log WHERE ts < ?`, time.Now().AddDate(0, 0, -LogRetentionDays).Unix())
		// Locate the boundary past the Nth row by primary key, so a NOT IN subquery does not
		// materialize twenty thousand IDs.
		_, _ = db.Exec(`DELETE FROM perapera_log WHERE id <= (SELECT id FROM perapera_log ORDER BY id DESC LIMIT 1 OFFSET ?)`, LogMaxRows)
	}
}

// ListLogs queries logs by filter, newest first.
func ListLogs(db *sql.DB, vid, level string, limit int) ([]*LogEntry, error) {
	if limit <= 0 || limit > LogMaxRows {
		limit = 200
	}
	// Prefer the remark as the display name, falling back to the nickname.
	query := `SELECT l.id, l.ts, l.level, l.source, l.vid, COALESCE(NULLIF(a.remark, ''), a.name, '') AS name, l.message
		FROM perapera_log l
		LEFT JOIN perapera_account a ON a.vid = l.vid
		WHERE 1=1`
	var args []any
	if vid != "" {
		query += ` AND l.vid = ?`
		args = append(args, vid)
	}
	if level != "" {
		query += ` AND l.level = ?`
		args = append(args, level)
	}
	query += ` ORDER BY l.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*LogEntry{}
	for rows.Next() {
		e := &LogEntry{}
		if err := rows.Scan(&e.ID, &e.TS, &e.Level, &e.Source, &e.Vid, &e.Name, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ClearLogs removes all logs.
func ClearLogs(db *sql.DB) error {
	_, err := db.Exec(`DELETE FROM perapera_log`)
	return err
}
