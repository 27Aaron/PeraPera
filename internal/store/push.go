// Persistence for push channel configs: one fixed row per channel type, read and written by
// type, supporting broadcast across several channels at once.
package store

import (
	"database/sql"
	"errors"
	"time"
)

// PushChannel is the configuration of a single push channel.
type PushChannel struct {
	Type    string `json:"type"`
	Enabled bool   `json:"enabled"`
	// Params is the channel's JSON parameter string (fields differ per channel); the caller
	// validates it before saving.
	Params string `json:"params"`
}

const pushSchema = `
CREATE TABLE IF NOT EXISTS perapera_push_channel (
  type       TEXT PRIMARY KEY,
  enabled    INTEGER NOT NULL DEFAULT 0,
  params     TEXT NOT NULL DEFAULT '{}',
  created_at INTEGER NOT NULL DEFAULT 0
);`

func ListPushChannels(db *sql.DB) ([]*PushChannel, error) {
	return queryPushChannels(db, `SELECT type, enabled, params FROM perapera_push_channel`)
}

func ListEnabledPushChannels(db *sql.DB) ([]*PushChannel, error) {
	return queryPushChannels(db, `SELECT type, enabled, params FROM perapera_push_channel WHERE enabled = 1`)
}

func queryPushChannels(db *sql.DB, query string) ([]*PushChannel, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*PushChannel{}
	for rows.Next() {
		c := &PushChannel{}
		var enabled int
		if err := rows.Scan(&c.Type, &enabled, &c.Params); err != nil {
			return nil, err
		}
		c.Enabled = enabled != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetPushChannel reads a single channel config; it returns ErrNotFound when none was ever saved.
func GetPushChannel(db *sql.DB, chType string) (*PushChannel, error) {
	row := db.QueryRow(`SELECT type, enabled, params FROM perapera_push_channel WHERE type = ?`, chType)
	c := &PushChannel{Type: chType}
	var enabled int
	err := row.Scan(&c.Type, &enabled, &c.Params)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.Enabled = enabled != 0
	return c, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// SavePushChannel saves a channel config and stays compatible with early tables that had an id column.
func SavePushChannel(db *sql.DB, c *PushChannel) error {
	if c.Type == "" {
		return errors.New("渠道类型不能为空")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`UPDATE perapera_push_channel SET enabled = ?, params = ? WHERE type = ?`, boolToInt(c.Enabled), c.Params, c.Type)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err = tx.Exec(`INSERT INTO perapera_push_channel (type, enabled, params, created_at) VALUES (?, ?, ?, ?)`, c.Type, boolToInt(c.Enabled), c.Params, time.Now().Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}
