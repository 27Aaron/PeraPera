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
  vid           TEXT PRIMARY KEY,
  refresh_token TEXT NOT NULL,
  device_id     TEXT NOT NULL,
  access_token  TEXT NOT NULL DEFAULT '',
  remark        TEXT NOT NULL DEFAULT '',
  rotated_at    INTEGER NOT NULL,
  created_at    INTEGER NOT NULL
);`

// Open opens the database, creating it if necessary, and applies migrations.
func Open(path string) (*sql.DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	// The modernc.org/sqlite DSN passes connection-level pragmas via _pragma. The path must
	// be made absolute first; otherwise url.URL treats the first segment as the URI authority
	// (file://data/...) and the driver reports "invalid uri authority".
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("解析数据库路径失败: %w", err)
	}
	dsn := (&url.URL{Scheme: "file", Path: abs}).String() + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)"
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
	// This file amounts to account control. SQLite does not tighten permissions on files it
	// creates, and the same applies to the WAL sidecar files.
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
	// The baseline is idempotent throughout (CREATE IF NOT EXISTS plus per-column
	// ensureColumn checks), so re-running it on an existing v1 database backfills columns
	// added later; a fresh database is stamped as version 1. To add a column later, add it
	// to the ensureColumn list in migrateBaseline; versioned databases get it as well.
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
	// Backfill the current-version columns so an empty database still ends up with the full schema.
	for _, column := range []struct{ table, name, def string }{
		{"perapera_account", "remark", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "name", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "avatar", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "user_vid", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "profile", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "card", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "shelf", "TEXT NOT NULL DEFAULT ''"},
		{"perapera_account", "details_cached_at", "INTEGER NOT NULL DEFAULT 0"},
		{"perapera_account", "profile_updated_at", "INTEGER NOT NULL DEFAULT 0"},
	} {
		if err := ensureColumn(db, column.table, column.name, column.def); err != nil {
			return err
		}
	}
	return nil
}

func ensureColumn(db schemaDB, table, column, definition string) error {
	rows, err := db.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, pk int
		var name, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if found {
		return nil
	}
	_, err = db.Exec(`ALTER TABLE ` + table + ` ADD COLUMN ` + column + ` ` + definition)
	return err
}

// Credential is the in-memory representation of a row in the perapera_account table.
type Credential struct {
	Vid          string
	RefreshToken string
	DeviceID     string
	AccessToken  string
	Remark       string
	Name         string
	Avatar       string
	UserVid      string
	// Detail cache: three raw JSON blobs and their fetch time; an empty string means no cache yet.
	Profile          string
	Card             string
	Shelf            string
	DetailsCachedAt  int64
	ProfileUpdatedAt int64
	RotatedAt        time.Time
	CreatedAt        time.Time
}

const selectCols = `vid, refresh_token, device_id, access_token, remark, name, avatar, user_vid, profile, card, shelf, rotated_at, created_at, details_cached_at, profile_updated_at`

func scanCredential(scan func(...any) error) (*Credential, error) {
	var c Credential
	var rotated, created int64
	if err := scan(&c.Vid, &c.RefreshToken, &c.DeviceID, &c.AccessToken, &c.Remark, &c.Name, &c.Avatar, &c.UserVid, &c.Profile, &c.Card, &c.Shelf, &rotated, &created, &c.DetailsCachedAt, &c.ProfileUpdatedAt); err != nil {
		return nil, err
	}
	c.RotatedAt = time.Unix(rotated, 0)
	c.CreatedAt = time.Unix(created, 0)
	return &c, nil
}

func Load(db *sql.DB, vid string) (*Credential, error) {
	row := db.QueryRow(`SELECT `+selectCols+` FROM perapera_account WHERE vid = ?`, vid)
	c, err := scanCredential(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return c, nil
}

// List returns all accounts ordered by creation time.
func List(db *sql.DB) ([]*Credential, error) {
	rows, err := db.Query(`SELECT ` + selectCols + ` FROM perapera_account ORDER BY created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Credential
	for rows.Next() {
		c, err := scanCredential(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Save UPSERTs a credential by vid. Call it immediately after every refresh returns a new
// refreshToken, or the rotated value is lost and the session breaks. The conflict branch
// does not update remark/name: a token rotation must not clear user-set display fields.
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

// UpdateTokens updates only an existing account: a refresh racing with a delete must not
// resurrect an account that was just removed.
func UpdateTokens(db *sql.DB, vid, accessToken, refreshToken, deviceID string) error {
	if vid == "" || refreshToken == "" || deviceID == "" {
		return errors.New("凭据字段不完整,拒绝写入")
	}
	res, err := db.Exec(`UPDATE perapera_account SET access_token = ?, refresh_token = ?, device_id = ?, rotated_at = ? WHERE vid = ?`,
		accessToken, refreshToken, deviceID, time.Now().Unix(), vid)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateRemark updates the account remark (the display name shown in the UI).
func UpdateRemark(db *sql.DB, vid, remark string) error {
	res, err := db.Exec(`UPDATE perapera_account SET remark = ? WHERE vid = ?`, remark, vid)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes the account record (it does not affect the session on the upstream service).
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
	if _, err := tx.Exec(`DELETE FROM perapera_config WHERE vid = ?`, vid); err != nil {
		return err
	}
	// Purge historical logs too, so the log page keeps no entries for the deleted account.
	if _, err := tx.Exec(`DELETE FROM perapera_log WHERE vid = ?`, vid); err != nil {
		return err
	}
	// Account-level settings (e.g. weekly reward reservations) end in ":<vid>"; re-scanning
	// the same account must not bring old reservations back.
	if _, err := tx.Exec(`DELETE FROM perapera_setting WHERE key LIKE '%:' || ?`, vid); err != nil {
		return err
	}
	return tx.Commit()
}
