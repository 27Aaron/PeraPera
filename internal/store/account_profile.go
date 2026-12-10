package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

// UpdateProfile updates the identity fields the UI renders. When remark is empty it is filled
// from the nickname once; a manually set remark is never overwritten.
func UpdateProfile(db *sql.DB, vid, name, avatar, userVid string) error {
	name = strings.TrimSpace(name)
	userVid = strings.TrimSpace(userVid)
	return execAffected(db, `UPDATE perapera_account
		SET name = ?, avatar = ?, user_vid = ?, profile_updated_at = ?,
		    remark = CASE WHEN remark = '' THEN ? ELSE remark END
		WHERE vid = ?`,
		name, avatar, userVid, time.Now().Unix(), name, vid)
}

// SaveDetailsCache persists only the whitelisted cache fields the UI renders, preserving
// existing cached columns whenever a source payload is empty.
func SaveDetailsCache(db *sql.DB, vid string, profile, card, shelf []byte) error {
	profile = compactJSON(profile, []string{"userVid", "name", "avatar"})
	card = compactJSON(card, []string{"startTime", "expiredTime", "expired", "remainTime"})
	if len(profile) == 0 && len(card) == 0 && len(shelf) == 0 {
		return nil
	}
	return execAffected(db, `UPDATE perapera_account SET
			profile = COALESCE(NULLIF(?, ''), profile),
			card = COALESCE(NULLIF(?, ''), card),
			shelf = COALESCE(NULLIF(?, ''), shelf),
			details_cached_at = ?
		WHERE vid = ?`, string(profile), string(card), string(shelf), time.Now().Unix(), vid)
}

// compactJSON extracts whitelisted fields from a JSON object. Empty input or JSON null returns
// nil (preserving any prior cache); non-JSON input is returned unchanged.
func compactJSON(raw []byte, fields []string) []byte {
	if len(raw) == 0 {
		return nil
	}
	var src map[string]any
	if json.Unmarshal(raw, &src) != nil {
		return raw
	}
	if src == nil {
		return nil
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
