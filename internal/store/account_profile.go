package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// UpdateProfile updates only the identity fields the web UI needs to render. When remark is
// empty it is filled from the nickname once; a manually set remark is never overwritten.
func UpdateProfile(db *sql.DB, vid, name, avatar, userVid string) error {
	name = strings.TrimSpace(name)
	userVid = strings.TrimSpace(userVid)
	res, err := db.Exec(`UPDATE perapera_account
		SET name = ?, avatar = ?, user_vid = ?, profile_updated_at = ?,
		    remark = CASE WHEN remark = '' THEN ? ELSE remark END
		WHERE vid = ?`,
		name, avatar, userVid, time.Now().Unix(), name, vid)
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

// SaveDetailsCache persists only the few cache fields the UI needs to render. When one
// source is empty because its fetch failed, the previous cache is kept so a network blip
// does not wipe the shelf and membership card.
func SaveDetailsCache(db *sql.DB, vid string, profile, card, shelf []byte) error {
	profile = compactJSON(profile, []string{"userVid", "name", "avatar"})
	card = compactJSON(card, []string{"startTime", "expiredTime", "expired", "remainTime"})
	// All three empty means the whole fetch failed: keep the old cache untouched, and do not
	// refresh the timestamp either, or the details page would show stale data as freshly fetched.
	if len(profile) == 0 && len(card) == 0 && len(shelf) == 0 {
		return nil
	}
	res, err := db.Exec(`UPDATE perapera_account SET
			profile = COALESCE(NULLIF(?, ''), profile),
			card = COALESCE(NULLIF(?, ''), card),
			shelf = COALESCE(NULLIF(?, ''), shelf),
			details_cached_at = ?
		WHERE vid = ?`, string(profile), string(card), string(shelf), time.Now().Unix(), vid)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrNotFound
	}
	return nil
}

// compactJSON extracts the given fields from raw JSON and re-serializes them; it returns
// the input unchanged when parsing fails.
func compactJSON(raw []byte, fields []string) []byte {
	var src map[string]any
	if json.Unmarshal(raw, &src) != nil {
		return raw
	}
	dst := make(map[string]any, len(fields))
	for _, field := range fields {
		if value, ok := src[field]; ok {
			dst[field] = value
		}
	}
	out, err := json.Marshal(dst)
	if err != nil {
		return raw
	}
	return out
}
