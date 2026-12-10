package web

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

func saveProfile(db *sql.DB, accountVid string, raw json.RawMessage) error {
	var user struct {
		User     json.RawMessage `json:"user"`
		Name     string          `json:"name"`
		Nickname string          `json:"nickname"`
		Avatar   string          `json:"avatar"`
		UserVid  json.Number     `json:"userVid"`
	}
	if err := json.Unmarshal(raw, &user); err != nil {
		return err
	}
	if len(user.User) > 0 && string(user.User) != "null" {
		nested := user.User
		user.User = nil
		if err := json.Unmarshal(nested, &user); err != nil {
			return err
		}
	}
	if user.Name == "" {
		user.Name = user.Nickname
	}
	if user.Name == "" {
		return errors.New("用户资料缺少昵称")
	}
	vid := user.UserVid.String()
	if vid == "" {
		vid = accountVid
	}
	if vid != accountVid {
		return fmt.Errorf("用户资料 ID 与账号不一致")
	}
	return store.UpdateProfile(db, vid, user.Name, user.Avatar, vid)
}

func syncProfile(ctx context.Context, db *sql.DB, client *upstream.Client, c *store.Credential) error {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	creds := toUpstream(c)
	fetch := func(cr *upstream.Credentials) (json.RawMessage, error) {
		cookie, err := client.WebCookie(ctx, cr)
		if err != nil {
			return nil, err
		}
		return client.WebUserInfo(ctx, cookie, c.Vid)
	}
	raw, err := fetch(creds)
	if errors.Is(err, upstream.ErrSessionExpired) {
		next, rerr := client.Refresh(ctx, creds)
		if rerr != nil {
			return rerr
		}
		raw, err = fetch(next)
	}
	if err != nil {
		return err
	}
	return saveProfile(db, c.Vid, raw)
}

func (s *Server) handleSyncProfile(w http.ResponseWriter, r *http.Request) {
	c := s.loadAccount(w, r.PathValue("vid"))
	if c == nil {
		return
	}
	if c.ProfileUpdatedAt == 0 {
		if err := syncProfile(r.Context(), s.db, s.client, c); err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		var err error
		if c, err = store.Load(s.db, c.Vid); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, toView(c))
}
