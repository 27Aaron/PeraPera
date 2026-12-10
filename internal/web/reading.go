// Reading challenge API layer: config read/write, run now, and daily scheduler.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

type readingConfigBody struct {
	Enabled    bool     `json:"enabled"`
	BookIDs    []string `json:"book_ids"`
	Minutes    int      `json:"minutes"`
	RunAt      string   `json:"run_at"`
	SkipIfRead *bool    `json:"skip_if_read"`
}

const (
	readingSkipIfReadKey    = "reading_skip_if_read:"
	todayReadSkipMinSeconds = 60
)

// readingConfigView includes skip_if_read alongside store.ReadingConfig so both /reading and
// /details expose the exact persisted preference (fixing reset-to-true on Challenge load).
func (s *Server) readingConfigView(cfg *store.ReadingConfig) map[string]any {
	return map[string]any{
		"vid": cfg.Vid, "enabled": cfg.Enabled, "book_ids": cfg.BookIDs,
		"minutes": cfg.Minutes, "run_at": cfg.RunAt,
		"skip_if_read":  s.readingSkipIfReadOn(cfg.Vid),
		"last_run_date": cfg.LastRunDate, "last_run_at": cfg.LastRunAt, "last_status": cfg.LastStatus,
		"run_book_id": cfg.RunBookID, "run_done": cfg.RunDone, "run_total": cfg.RunTotal,
	}
}

func (s *Server) handleReadingConfig(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	if s.loadAccount(w, vid) == nil {
		return
	}
	if r.Method == http.MethodPost {
		var body readingConfigBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
			return
		}
		if parsed, err := time.Parse("15:04", body.RunAt); err != nil || parsed.Format("15:04") != body.RunAt {
			writeErr(w, http.StatusBadRequest, errors.New("执行时间格式应为 HH:MM,如 03:00"))
			return
		}
		if body.Minutes <= 0 || body.Minutes > 480 {
			writeErr(w, http.StatusBadRequest, errors.New("阅读时长需在 1~480 分钟之间"))
			return
		}
		seen := make(map[string]bool, len(body.BookIDs))
		ids := make([]string, 0, len(body.BookIDs))
		for _, id := range body.BookIDs {
			id = strings.TrimSpace(id)
			if id == "" || strings.ContainsAny(id, ",\r\n") {
				writeErr(w, http.StatusBadRequest, errors.New("书籍 ID 无效"))
				return
			}
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
		if err := store.SaveReadingConfig(s.db, &store.ReadingConfig{
			Vid: vid, Enabled: body.Enabled, BookIDs: ids, Minutes: body.Minutes, RunAt: body.RunAt,
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if body.SkipIfRead != nil {
			v := "0"
			if *body.SkipIfRead {
				v = "1"
			}
			if err := store.SetSetting(s.db, readingSkipIfReadKey+vid, v); err != nil {
				writeErr(w, http.StatusInternalServerError, err)
				return
			}
		}
	}

	cfg, err := store.GetReadingConfig(s.db, vid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	resp := s.readingConfigView(cfg)
	resp["running"] = s.farmRunning(vid)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) readingSkipIfReadOn(vid string) bool {
	return s.boolSetting(readingSkipIfReadKey+vid, true)
}

func (s *Server) todayAlreadyRead(ctx context.Context, vid string) (int, bool) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	data, _, err := s.weeklyCall(ctx, vid, func(creds *upstream.Credentials) (json.RawMessage, error) {
		return s.client.WeeklyExchange(ctx, creds, 0, 0, 0)
	})
	if err != nil {
		return 0, false
	}
	var rw upstream.WeeklyRewards
	if json.Unmarshal(data, &rw) != nil {
		return 0, false
	}
	return rw.TodayReadSeconds(time.Now())
}

func (s *Server) shelfBookIDs(ctx context.Context, vid string) ([]string, error) {
	shelf, _, err := withCreds(s, ctx, vid, func(creds *upstream.Credentials) (*upstream.ShelfSync, error) {
		return s.client.ShelfSync(ctx, creds)
	})
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(shelf.Books))
	for _, b := range shelf.Books {
		ids = append(ids, b.BookID)
	}
	return ids, nil
}

func (s *Server) handleReadingRun(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	if s.loadAccount(w, vid) == nil {
		return
	}
	cfg, err := store.GetReadingConfig(s.db, vid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	bookIDs := cfg.BookIDs
	if len(bookIDs) == 0 {
		ids, err := s.shelfBookIDs(r.Context(), vid)
		if err != nil {
			writeErr(w, http.StatusBadGateway, fmt.Errorf("书架获取失败: %w", err))
			return
		}
		if len(ids) == 0 {
			writeErr(w, http.StatusBadRequest, errors.New("书架为空,无法随机选择书籍"))
			return
		}
		bookIDs = ids
	}
	// Reload credentials after shelfBookIDs so any rotation performed during shelf sync is used immediately.
	c := s.loadAccount(w, vid)
	if c == nil {
		return
	}
	var task upstream.FarmTask
	if bookID, done, total, ok := cfg.ResumeTask(); ok {
		task = upstream.FarmTask{BookID: bookID, Done: done, Total: total}
	} else {
		task = upstream.NewFarmTask(bookIDs, cfg.Minutes)
	}
	if err := s.startFarmWithTitle(vid, task, toUpstream(c), bookTitleFromShelf(c.Shelf, task.BookID)); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errFarmAlreadyRunning) {
			status = http.StatusConflict
		}
		writeErr(w, status, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"started": true, "resumed": task.Done > 0})
}

type farmSessionHandle struct {
	cancel context.CancelFunc
	ctrl   *upstream.FarmControl
}

var errFarmAlreadyRunning = errors.New("该账号已有阅读会话在进行中")

func (s *Server) farmRunning(vid string) bool {
	s.farmMu.Lock()
	defer s.farmMu.Unlock()
	_, ok := s.farms[vid]
	return ok
}

func (s *Server) startFarm(vid string, task upstream.FarmTask, creds *upstream.Credentials) error {
	return s.startFarmWithTitle(vid, task, creds, s.readingBookTitle(vid, task.BookID))
}

func (s *Server) startFarmWithTitle(vid string, task upstream.FarmTask, creds *upstream.Credentials, bookTitle string) error {
	s.farmMu.Lock()
	if _, running := s.farms[vid]; running || s.closing {
		s.farmMu.Unlock()
		return errFarmAlreadyRunning
	}
	ctrl := upstream.NewFarmControl()
	runCtx, runCancel := context.WithCancel(s.ctx)
	s.farms[vid] = &farmSessionHandle{cancel: runCancel, ctrl: ctrl}
	s.farmWG.Add(1)
	s.farmMu.Unlock()

	today := time.Now().Format("2006-01-02")
	book := "《" + bookTitle + "》"
	if err := store.SaveReadingRunState(s.db, vid, today, book+"正在阅读…", &store.RunProgress{BookID: task.BookID, Done: task.Done, Total: task.Total}); err != nil {
		s.farmMu.Lock()
		delete(s.farms, vid)
		s.farmMu.Unlock()
		runCancel()
		s.farmWG.Done()
		return fmt.Errorf("保存阅读任务状态失败: %w", err)
	}
	s.logf("info", "farm", vid, "%s阅读会话已启动,目标 %.1f 分钟%s", book, float64(task.Total)*0.5, resumeNote(task.Done))

	go func() {
		defer s.farmWG.Done()
		released := false
		releaseFarm := func() {
			if released {
				return
			}
			released = true
			s.farmMu.Lock()
			delete(s.farms, vid)
			s.farmMu.Unlock()
			runCancel()
		}
		defer releaseFarm()

		const maxRetries = 2
		var (
			result       *upstream.FarmResult
			err          error
			retries      int
			heartbeats   int
			attemptCreds = creds
		)
	retryLoop:
		for {
			attemptCtx, attemptCancel := context.WithTimeout(runCtx, time.Duration(task.Total-task.Done+10)*time.Minute)
			var next *upstream.Credentials
			result, next, err = s.client.FarmSession(attemptCtx, attemptCreds, task, func(done, total int, msg string) {
				heartbeats++
				if serr := store.SaveReadingRunState(s.db, vid, today, fmt.Sprintf("正在阅读%s%.1f/%d 分钟", book, float64(done)*0.5, total/2), &store.RunProgress{BookID: task.BookID, Done: done, Total: total}); serr != nil {
					s.logf("error", "farm", vid, "阅读进度保存失败: %v", serr)
				}
				if heartbeats == 1 || heartbeats%10 == 0 {
					s.logf("info", "farm", vid, "正在阅读%s%.1f/%d 分钟", book, float64(done)*0.5, total/2)
				}
			}, ctrl)
			attemptCancel()
			if next != nil {
				attemptCreds = next
			}
			if err == nil || retries >= maxRetries || ctrl.Stopped() || runCtx.Err() != nil {
				break
			}
			retries++
			task.Done = result.Done
			note := fmt.Sprintf("%s会话失败(%s),5 分钟后第 %d/%d 次重试", book, err, retries, maxRetries)
			s.logf("warn", "farm", vid, "%s", note)
			_ = store.SaveReadingRunState(s.db, vid, today, note, &store.RunProgress{BookID: task.BookID, Done: task.Done, Total: task.Total})
			timer := time.NewTimer(5 * time.Minute)
			select {
			case <-runCtx.Done():
				timer.Stop()
				break retryLoop
			case <-timer.C:
			}
		}

		minutesText := fmt.Sprintf("%.1f 分钟", float64(result.Done)*0.5)
		status, level := fmt.Sprintf("%s完成:阅读 %s", book, minutesText), "info"
		switch {
		case ctrl.Stopped():
			status, level = fmt.Sprintf("%s已停止(已记 %s)", book, minutesText), "warn"
		case err != nil:
			status, level = fmt.Sprintf("%s失败(已重试 %d 次):%v", book, retries, err), "error"
		case result.Err != "":
			status, level = fmt.Sprintf("%s中断(已记 %s):%s", book, minutesText, result.Err), "warn"
		}
		if s.ctx.Err() != nil && !ctrl.Stopped() {
			return
		}
		if serr := store.SaveReadingRunState(s.db, vid, today, status, nil); serr != nil {
			s.logf("error", "farm", vid, "阅读结果保存失败: %v", serr)
		}
		s.logf(level, "farm", vid, "%s", status)
		// Mark the reading session finished before potentially slow push/summary HTTP calls.
		releaseFarm()

		switch {
		case ctrl.Stopped():
		case err != nil:
			s.notifyFarmResult(vid, "error", "阅读会话失败",
				fmt.Sprintf("%s自动阅读失败(已重试 %d 次):%v;明日将自动重试", book, retries, err))
		case result.Err != "":
			s.notifyFarmResult(vid, "warn", "阅读中断",
				fmt.Sprintf("%s记录 %s 后中断:%s;当日任务结束,再次执行将重新计时", book, minutesText, result.Err))
		default:
			body := fmt.Sprintf("%s\n已阅读 %s", bookTitle, minutesText)
			if reward := s.weeklyRewardSummary(vid); reward != "" {
				body += "\n\n本周奖励:\n" + reward
			}
			s.notifyFarmResult(vid, "info", "今日阅读完成", body)
		}
	}()
	return nil
}

func (s *Server) ResumeInterrupted() {
	cfgs, err := store.ListEnabledReadingConfigs(s.db)
	if err != nil {
		return
	}
	for _, cfg := range cfgs {
		bookID, done, total, ok := cfg.ResumeTask()
		if !ok {
			continue
		}
		c, err := store.Load(s.db, cfg.Vid)
		if err != nil {
			continue
		}
		title := bookTitleFromShelf(c.Shelf, bookID)
		s.logf("info", "farm", cfg.Vid, "《%s》续跑上次未完成的阅读会话(已完成 %.1f/%.1f 分钟)", title, float64(done)*0.5, float64(total)*0.5)
		if err := s.startFarmWithTitle(cfg.Vid, upstream.FarmTask{BookID: bookID, Done: done, Total: total}, toUpstream(c), title); err != nil && !errors.Is(err, errFarmAlreadyRunning) {
			s.logf("error", "farm", cfg.Vid, "续跑阅读任务失败: %v", err)
		}
	}
}

func (s *Server) handleReadingStop(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	s.farmMu.Lock()
	h, ok := s.farms[vid]
	s.farmMu.Unlock()
	if !ok {
		writeErr(w, http.StatusConflict, errors.New("没有进行中的阅读会话"))
		return
	}
	h.ctrl.Stop()
	h.cancel()
	writeJSON(w, http.StatusOK, map[string]bool{"stopped": true})
}

func (s *Server) StartFarmScheduler(ctx context.Context) {
	s.startPeriodic(ctx, 0, 30*time.Second, s.tickFarm)
}

func (s *Server) tickFarm(ctx context.Context) {
	cfgs, err := store.ListEnabledReadingConfigs(s.db)
	if err != nil {
		s.logf("error", "farm", "", "读取配置失败: %v", err)
		return
	}
	now := time.Now()
	today, nowHM := now.Format("2006-01-02"), now.Format("15:04")
	for _, cfg := range cfgs {
		if ctx.Err() != nil {
			return
		}
		if s.farmRunning(cfg.Vid) || cfg.LastRunDate == today || nowHM < cfg.RunAt {
			continue
		}
		if s.readingSkipIfReadOn(cfg.Vid) {
			if sec, ok := s.todayAlreadyRead(ctx, cfg.Vid); ok && sec >= todayReadSkipMinSeconds {
				status := fmt.Sprintf("今日已阅读 %.1f 分钟,跳过自动阅读", float64(sec)/60)
				if err := store.SaveReadingRunState(s.db, cfg.Vid, today, status, nil); err != nil {
					s.logf("error", "farm", cfg.Vid, "保存调度状态失败: %v", err)
				}
				s.logf("info", "farm", cfg.Vid, "%s", status)
				continue
			}
		}
		bookIDs := cfg.BookIDs
		if len(bookIDs) == 0 {
			ids, err := s.shelfBookIDs(ctx, cfg.Vid)
			if err != nil || len(ids) == 0 {
				status := "书架为空,跳过今日调度"
				if err != nil {
					status = fmt.Sprintf("书架获取失败(%v),跳过今日调度", err)
				}
				if err := store.SaveReadingRunState(s.db, cfg.Vid, today, status, nil); err != nil {
					s.logf("error", "farm", cfg.Vid, "保存调度状态失败: %v", err)
				}
				s.logf("warn", "farm", cfg.Vid, "%s", status)
				continue
			}
			bookIDs = ids
			s.logf("info", "farm", cfg.Vid, "未选择书单,今日从书架随机选一本(共 %d 本可选)", len(ids))
		}
		c, err := store.Load(s.db, cfg.Vid)
		if err != nil {
			s.logf("error", "farm", cfg.Vid, "凭据加载失败: %v", err)
			continue
		}
		task := upstream.NewFarmTask(bookIDs, cfg.Minutes)
		title := bookTitleFromShelf(c.Shelf, task.BookID)
		s.logf("info", "farm", cfg.Vid, "调度器触发每日阅读:《%s》(计划 %s,目标 %.1f 分钟)", title, cfg.RunAt, float64(task.Total)*0.5)
		if err := s.startFarmWithTitle(cfg.Vid, task, toUpstream(c), title); err != nil && !errors.Is(err, errFarmAlreadyRunning) {
			s.logf("error", "farm", cfg.Vid, "启动阅读任务失败: %v", err)
		}
	}
}

func resumeNote(done int) string {
	if done > 0 {
		return fmt.Sprintf("(续跑,已完成 %.1f 分钟)", float64(done)*0.5)
	}
	return ""
}

// Close drains all reading sessions, schedulers, QR login goroutines, and in-flight
// credential refreshes before returning so db.Close() never races with background writes.
func (s *Server) Close() {
	s.farmMu.Lock()
	s.closing = true
	if s.cancel != nil {
		s.cancel()
	}
	s.farmMu.Unlock()
	s.farmWG.Wait()
	s.bgWG.Wait()
	if s.logins != nil {
		s.logins.close()
	}
	if s.client != nil {
		s.client.WaitRefreshes()
	}
}
