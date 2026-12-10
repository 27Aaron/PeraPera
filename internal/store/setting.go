// Global key-value settings for server state that must survive restarts, such as the web
// session signing key.
package store

import (
	"database/sql"
	"errors"
)

const settingsSchema = `
CREATE TABLE IF NOT EXISTS perapera_setting (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);`

// GetSetting reads a setting; it returns ErrNotFound when the key is missing.
func GetSetting(db *sql.DB, key string) (string, error) {
	var v string
	err := db.QueryRow(`SELECT value FROM perapera_setting WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return v, err
}

// SetSetting UPSERTs a setting.
func SetSetting(db *sql.DB, key, value string) error {
	_, err := db.Exec(`
		INSERT INTO perapera_setting (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}
