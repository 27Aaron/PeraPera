// Package store persists upstream credentials to SQLite, keyed by vid (the upstream user ID).
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("账号不存在")

const schema = `
CREATE TABLE IF NOT EXISTS perapera_account (
  vid                TEXT PRIMARY KEY,
  refresh_token      TEXT NOT NULL,
  device_id          TEXT NOT NULL,
  access_token       TEXT NOT NULL DEFAULT '',
  remark             TEXT NOT NULL DEFAULT '',
  name               TEXT NOT NULL DEFAULT '',
  avatar             TEXT NOT NULL DEFAULT '',
  user_vid           TEXT NOT NULL DEFAULT '',
  profile            TEXT NOT NULL DEFAULT '',
  card               TEXT NOT NULL DEFAULT '',
  shelf              TEXT NOT NULL DEFAULT '',
  rotated_at         INTEGER NOT NULL,
  created_at         INTEGER NOT NULL,
  details_cached_at  INTEGER NOT NULL DEFAULT 0,
  profile_updated_at INTEGER NOT NULL DEFAULT 0
);`

// Open opens the database, creating it if necessary, and applies migrations.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	// Resolve to an absolute path first so url.URL does not treat the first segment as an authority.
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("解析数据库路径失败: %w", err)
	}
	dsn := (&url.URL{Scheme: "file", Path: abs}).String() +
		"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)&_pragma=temp_store(MEMORY)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("连接数据库失败: %w", err)
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	for _, p := range []string{path, path + "-wal", path + "-shm"} {
		_ = os.Chmod(p, 0o600)
	}
	return db, nil
}

// migrate upgrades the schema and version in one transaction, keeping the old version on failure.
func migrate(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS perapera_schema (version INTEGER PRIMARY KEY)`); err != nil {
		return err
	}
	var version int
	if err := tx.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM perapera_schema`).Scan(&version); err != nil {
		return err
	}
	if version > 1 {
		return fmt.Errorf("数据库版本 %d 高于程序支持的版本 1", version)
	}
	if err := migrateBaseline(tx); err != nil {
		return err
	}
	if version == 0 {
		if _, err := tx.Exec(`INSERT INTO perapera_schema(version) VALUES (1)`); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type schemaDB interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
}

func migrateBaseline(db schemaDB) error {
	for _, stmt := range []string{schema, readingSchema, readingIndexes, logsSchema, pushSchema, settingsSchema} {
		if _, err := db.Exec(stmt); err != nil {
			return err
		}
	}
	existing, err := tableColumns(db, "perapera_account")
	if err != nil {
		return err
	}
	for _, col := range []struct{ name, def string }{
		{"remark", "TEXT NOT NULL DEFAULT ''"},
		{"name", "TEXT NOT NULL DEFAULT ''"},
		{"avatar", "TEXT NOT NULL DEFAULT ''"},
		{"user_vid", "TEXT NOT NULL DEFAULT ''"},
		{"profile", "TEXT NOT NULL DEFAULT ''"},
		{"card", "TEXT NOT NULL DEFAULT ''"},
		{"shelf", "TEXT NOT NULL DEFAULT ''"},
		{"details_cached_at", "INTEGER NOT NULL DEFAULT 0"},
		{"profile_updated_at", "INTEGER NOT NULL DEFAULT 0"},
	} {
		if !existing[col.name] {
			if _, err := db.Exec(`ALTER TABLE perapera_account ADD COLUMN ` + col.name + ` ` + col.def); err != nil {
				return err
			}
		}
	}
	return nil
}

func tableColumns(db schemaDB, table string) (map[string]bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// Credential is the in-memory representation of a row in the perapera_account table.
type Credential struct {
	Vid              string
	RefreshToken     string
	DeviceID         string
	AccessToken      string
	Remark           string
	Name             string
	Avatar           string
	UserVid          string
	Profile          string
	Card             string
	Shelf            string
	DetailsCachedAt  int64
	ProfileUpdatedAt int64
	RotatedAt        time.Time
	CreatedAt        time.Time
}

const (
	selectCols = `vid, refresh_token, device_id, access_token, remark, name, avatar, user_vid, profile, card, shelf, rotated_at, created_at, details_cached_at, profile_updated_at`
	listCols   = `vid, refresh_token, device_id, access_token, remark, name, avatar, user_vid, rotated_at, created_at, details_cached_at, profile_updated_at`
)

func Load(db *sql.DB, vid string) (*Credential, error) {
	var c Credential
	var rotated, created int64
	err := db.QueryRow(`SELECT `+selectCols+` FROM perapera_account WHERE vid = ?`, vid).Scan(
		&c.Vid, &c.RefreshToken, &c.DeviceID, &c.AccessToken, &c.Remark, &c.Name, &c.Avatar, &c.UserVid,
		&c.Profile, &c.Card, &c.Shelf, &rotated, &created, &c.DetailsCachedAt, &c.ProfileUpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	c.RotatedAt, c.CreatedAt = time.Unix(rotated, 0), time.Unix(created, 0)
	return &c, nil
}

// List returns all accounts ordered by creation time, omitting the large cached detail blobs
// (Profile/Card/Shelf) so listing and scheduler ticks do not scan SQLite overflow pages.
func List(db *sql.DB) ([]*Credential, error) {
	rows, err := db.Query(`SELECT ` + listCols + ` FROM perapera_account ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Credential
	for rows.Next() {
		var c Credential
		var rotated, created int64
		if err := rows.Scan(
			&c.Vid, &c.RefreshToken, &c.DeviceID, &c.AccessToken, &c.Remark, &c.Name, &c.Avatar, &c.UserVid,
			&rotated, &created, &c.DetailsCachedAt, &c.ProfileUpdatedAt,
		); err != nil {
			return nil, err
		}
		c.RotatedAt, c.CreatedAt = time.Unix(rotated, 0), time.Unix(created, 0)
		out = append(out, &c)
	}
	return out, rows.Err()
}

func execAffected(db *sql.DB, query string, args ...any) error {
	res, err := db.Exec(query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Save UPSERTs a credential by vid without overwriting user-set display fields on conflict.
func Save(db *sql.DB, c *Credential) error {
	if c.Vid == "" || c.RefreshToken == "" || c.DeviceID == "" {
		return errors.New("凭据字段不完整,拒绝写入")
	}
	now := time.Now().Unix()
	_, err := db.Exec(`
		INSERT INTO perapera_account (vid, refresh_token, device_id, access_token, remark, rotated_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(vid) DO UPDATE SET
			refresh_token = excluded.refresh_token,
			device_id = excluded.device_id,
			access_token = excluded.access_token,
			rotated_at = excluded.rotated_at`,
		c.Vid, c.RefreshToken, c.DeviceID, c.AccessToken, c.Remark, now, now)
	return err
}

// UpdateTokens updates only an existing account so a refresh racing with Delete cannot resurrect it.
func UpdateTokens(db *sql.DB, vid, accessToken, refreshToken, deviceID string) error {
	if vid == "" || refreshToken == "" || deviceID == "" {
		return errors.New("凭据字段不完整,拒绝写入")
	}
	return execAffected(db, `UPDATE perapera_account SET access_token = ?, refresh_token = ?, device_id = ?, rotated_at = ? WHERE vid = ?`,
		accessToken, refreshToken, deviceID, time.Now().Unix(), vid)
}

// UpdateRemark updates the account remark (the display name shown in the UI).
func UpdateRemark(db *sql.DB, vid, remark string) error {
	return execAffected(db, `UPDATE perapera_account SET remark = ? WHERE vid = ?`, remark, vid)
}

// Delete removes the account and all its local configs, logs, and ":<vid>" settings atomically.
func Delete(db *sql.DB, vid string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM perapera_account WHERE vid = ?`, vid)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	for _, stmt := range []string{
		`DELETE FROM perapera_config WHERE vid = ?`,
		`DELETE FROM perapera_log WHERE vid = ?`,
	} {
		if _, err := tx.Exec(stmt, vid); err != nil {
			return err
		}
	}
	// Exact suffix match on ":<vid>" avoids SQL LIKE wildcard injection when vid contains '%' or '_'.
	suffix := ":" + vid
	if _, err := tx.Exec(`DELETE FROM perapera_setting WHERE length(key) > length(?) AND substr(key, -length(?)) = ?`, suffix, suffix, suffix); err != nil {
		return err
	}
	return tx.Commit()
}
