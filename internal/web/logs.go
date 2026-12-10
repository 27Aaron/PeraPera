// Log query API and Server-wide logging entry point.
package web

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"github.com/27Aaron/PeraPera/internal/store"
)

func (s *Server) logf(level, source, vid, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	store.AddLog(s.db, level, source, vid, message)
	if vid == "" {
		log.Printf("[%s] %s", source, message)
	} else {
		log.Printf("[%s] %s %s", source, vid, message)
	}
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodDelete:
		if err := store.ClearLogs(s.db); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		logs, err := store.ListLogs(s.db, r.URL.Query().Get("vid"), r.URL.Query().Get("level"), limit)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, logs)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("不支持的方法"))
	}
}
