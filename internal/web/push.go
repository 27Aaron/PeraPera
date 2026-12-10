// Push settings API and session result broadcasts.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/27Aaron/PeraPera/internal/notify"
	"github.com/27Aaron/PeraPera/internal/store"
)

var pushTypes = []string{notify.TypeBark, notify.TypeTelegram, notify.TypeServerChan, notify.TypePushPlus}

func mergePushParams(chType, savedJSON string) map[string]string {
	params := notify.DefaultParams(chType)
	var saved map[string]string
	if savedJSON != "" && json.Unmarshal([]byte(savedJSON), &saved) == nil {
		for k, v := range saved {
			params[k] = v
		}
	}
	return params
}

func (s *Server) handlePushChannels(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		s.handlePushSave(w, r)
		return
	}
	rows, err := store.ListPushChannels(s.db)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	stored := make(map[string]*store.PushChannel, len(rows))
	for _, ch := range rows {
		stored[ch.Type] = ch
	}
	out := make([]map[string]any, 0, len(pushTypes))
	for _, chType := range pushTypes {
		enabled, raw := false, ""
		if ch, ok := stored[chType]; ok {
			enabled, raw = ch.Enabled, ch.Params
		}
		out = append(out, map[string]any{
			"type": chType, "enabled": enabled, "params": mergePushParams(chType, raw),
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePushSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Type    string            `json:"type"`
		Enabled bool              `json:"enabled"`
		Params  map[string]string `json:"params"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if !notify.ValidType(body.Type) {
		writeErr(w, http.StatusBadRequest, errors.New("不支持的推送渠道类型"))
		return
	}
	params := notify.DefaultParams(body.Type)
	for key, value := range body.Params {
		params[key] = strings.TrimSpace(value)
	}
	if body.Enabled {
		for _, key := range notify.RequiredParams(body.Type) {
			if params[key] == "" {
				writeErr(w, http.StatusBadRequest, fmt.Errorf("启用前请先填写 %s", key))
				return
			}
		}
	}
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	if err := store.SavePushChannel(s.db, &store.PushChannel{
		Type: body.Type, Enabled: body.Enabled, Params: string(paramsJSON),
	}); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"type": body.Type, "enabled": body.Enabled, "params": params})
}

func (s *Server) handlePushTest(w http.ResponseWriter, r *http.Request) {
	chType := r.PathValue("type")
	if !notify.ValidType(chType) {
		writeErr(w, http.StatusBadRequest, errors.New("不支持的推送渠道类型"))
		return
	}
	raw := ""
	if ch, err := store.GetPushChannel(s.db, chType); err == nil {
		raw = ch.Params
	}
	params := mergePushParams(chType, raw)
	var body struct {
		Params map[string]string `json:"params"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	for key, value := range body.Params {
		params[key] = value
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := notify.Send(ctx, chType, params, "PeraPera 测试通知", "收到这条消息说明推送配置有效。"); err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// notifyFarmResult broadcasts to all enabled channels with independent 15s timeouts per channel.
func (s *Server) notifyFarmResult(vid, level, title, body string) {
	channels, err := store.ListEnabledPushChannels(s.db)
	if err != nil || len(channels) == 0 {
		return
	}
	emblem := "✅ "
	if level != "info" {
		emblem = "⚠️ "
	}
	base := s.ctx
	if base == nil {
		base = context.Background()
	}
	for _, ch := range channels {
		if base.Err() != nil {
			return
		}
		var params map[string]string
		if json.Unmarshal([]byte(ch.Params), &params) != nil {
			continue
		}
		channelCtx, channelCancel := context.WithTimeout(base, 15*time.Second)
		if err := notify.Send(channelCtx, ch.Type, params, emblem+title, body); err != nil {
			s.logf("warn", "push", vid, "%s 渠道推送失败: %v", ch.Type, err)
		} else {
			s.logf("info", "push", vid, "%s 渠道推送成功: %s", ch.Type, title)
		}
		channelCancel()
	}
}

func bookTitleFromShelf(shelfJSON, bookID string) string {
	if shelfJSON == "" {
		return bookID
	}
	var shelf []struct {
		BookID string `json:"bookId"`
		Title  string `json:"title"`
	}
	if json.Unmarshal([]byte(shelfJSON), &shelf) != nil {
		return bookID
	}
	for _, b := range shelf {
		if b.BookID == bookID && b.Title != "" {
			return b.Title
		}
	}
	return bookID
}

func (s *Server) readingBookTitle(vid, bookID string) string {
	c, err := store.Load(s.db, vid)
	if err != nil {
		return bookID
	}
	return bookTitleFromShelf(c.Shelf, bookID)
}
