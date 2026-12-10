// Reading challenge API layer: config read/write, run now, and the in-process daily scheduler.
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
	SkipIfRead *bool    `json:"skip_if_read"` // when omitted, keep the stored value; if never stored, default to on
}

// readingSkipIfReadKey is the perapera_setting key prefix for the "skip if already read
// today" switch, value "1"/"0"; when unset it counts as on (issue #134: only top up reading
// on days it was missed).
const readingSkipIfReadKey = "reading_skip_if_read:"

// todayReadSkipMinSeconds is the "already read today" threshold, matching the service's
// reading-day semantics (>=1 minute of reading counts as a day): under a minute counts as
// unread and triggers a top-up, avoiding missed check-in days.
const todayReadSkipMinSeconds = 60

func (s *Server) handleReadingConfig(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	if _, err := store.Load(s.db, vid); errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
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
		seen := map[string]bool{}
		ids := []string{}
		for _, id := range body.BookIDs {
			id = strings.TrimSpace(id)
			if id == "" || strings.ContainsAny(id, ",\r\n") {
				writeErr(w, 400, errors.New("书籍 ID 无效"))
				return
			}
			if !seen[id] {
				ids = append(ids, id)
				seen[id] = true
			}
		}
		body.BookIDs = ids
		// An empty book list is allowed: leave it empty to "pick a random book from the shelf
		// each day", resolved live at scheduling and session start.
		if err := store.SaveReadingConfig(s.db, &store.ReadingConfig{
			Vid:     vid,
			Enabled: body.Enabled,
			BookIDs: body.BookIDs,
			Minutes: body.Minutes,
			RunAt:   body.RunAt,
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
	running := s.farmRunning(vid)
	writeJSON(w, http.StatusOK, map[string]any{
		"vid": cfg.Vid, "enabled": cfg.Enabled, "book_ids": cfg.BookIDs,
		"minutes": cfg.Minutes, "run_at": cfg.RunAt,
		"skip_if_read":  s.readingSkipIfReadOn(vid),
		"last_run_date": cfg.LastRunDate, "last_run_at": cfg.LastRunAt, "last_status": cfg.LastStatus,
		"run_book_id": cfg.RunBookID, "run_done": cfg.RunDone, "run_total": cfg.RunTotal,
		"running": running,
	})
}

func (s *Server) readingSkipIfReadOn(vid string) bool {
	if v, err := store.GetSetting(s.db, readingSkipIfReadKey+vid); err == nil {
		return v == "1"
	}
	return true
}

// todayAlreadyRead returns the account's reading seconds for today (weekReadDaysDetail, the
// same source the service uses). ok=false means the state cannot be determined (query failed
// or detail missing): the caller treats it as unread (fail-open), since it is better to read
// extra than to miss a day; the tool's job is to preserve the check-in streak.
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

// shelfBookIDs fetches the readable book IDs from the shelf for random selection when no book
// list is configured. On session expiry it refreshes and retries once; rotated credentials
// are persisted by client.OnRefresh. ShelfSync already filters out audiobook albums and other
// entries without a bookId.
func (s *Server) shelfBookIDs(ctx context.Context, vid string) ([]string, error) {
	c, err := store.Load(s.db, vid)
	if err != nil {
		return nil, err
	}
	creds := toUpstream(c)
	shelf, err := s.client.ShelfSync(ctx, creds)
	if errors.Is(err, upstream.ErrSessionExpired) {
		next, rerr := s.client.Refresh(ctx, creds)
		if rerr != nil {
			return nil, fmt.Errorf("会话已过期且续期失败: %w", rerr)
		}
		shelf, err = s.client.ShelfSync(ctx, next)
	}
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(shelf.Books))
	for _, b := range shelf.Books {
		ids = append(ids, b.BookID)
	}
	return ids, nil
}

// handleReadingRun starts one reading session immediately (asynchronously); run state is
// written to the database and visible via the config endpoint the frontend polls.
func (s *Server) handleReadingRun(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	c, err := store.Load(s.db, vid)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	cfg, err := store.GetReadingConfig(s.db, vid)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// If today has an unfinished session (stopped by mistake or interrupted), resume it;
	// otherwise start a new one.
	bookIDs := cfg.BookIDs
	if len(bookIDs) == 0 {
		// No book list selected: pick a random book from the shelf (fetched live so newly added books are eligible).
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
	var task upstream.FarmTask
	if bookID, done, total, ok := cfg.ResumeTask(); ok {
		task = upstream.FarmTask{BookID: bookID, Done: done, Total: total}
	} else {
		task = upstream.NewFarmTask(bookIDs, cfg.Minutes)
	}
	if err := s.startFarm(vid, task, toUpstream(c)); err != nil {
		if errors.Is(err, errFarmAlreadyRunning) {
			writeErr(w, http.StatusConflict, err)
		} else {
			writeErr(w, http.StatusInternalServerError, err)
		}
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
	s.farmMu.Lock()
	if _, running := s.farms[vid]; running || s.closing {
		s.farmMu.Unlock()
		return errFarmAlreadyRunning
	}
	ctrl := upstream.NewFarmControl()
	// The session ctx and handle share one cancel: the "Stop" button calls it to terminate
	// the whole session, including retry waits; each attempt computes its own timeout from
	// the remaining progress inside the loop.
	runCtx, runCancel := context.WithCancel(s.ctx)
	s.farms[vid] = &farmSessionHandle{cancel: runCancel, ctrl: ctrl}
	s.farmWG.Add(1)
	s.farmMu.Unlock()

	today := time.Now().Format("2006-01-02")
	// Prefix the book title in logs and status text so the log page shows which book is
	// being read at a glance.
	book := "《" + s.readingBookTitle(vid, task.BookID) + "》"
	// Mark the date first to prevent the scheduler from triggering again the same day;
	// manual runs also count for the day.
	if err := store.SaveReadingRunState(s.db, vid, today, book+"正在阅读…", &store.RunProgress{BookID: task.BookID, Done: task.Done, Total: task.Total}); err != nil {
		s.farmMu.Lock()
		delete(s.farms, vid)
		s.farmMu.Unlock()
		runCancel()
		s.farmWG.Done()
		return fmt.Errorf("保存阅读任务状态失败: %w", err)
	}
	s.logf("info", "farm", vid, "%s阅读会话已启动,目标 %.1f 分钟%s",
		book, float64(task.Total)*0.5, resumeNote(task.Done))

	go func() {
		defer s.farmWG.Done()
		defer func() {
			s.farmMu.Lock()
			delete(s.farms, vid)
			s.farmMu.Unlock()
			runCancel()
		}()

		// Credentials rotated mid-session are persisted immediately by client.OnRefresh.
		// Session failures (network etc.) retry automatically after 5 minutes, at most 2
		// times, without sending push notifications during retries; an interruption
		// (mid-session rejection by the service) may be a risk-control signal, so do not
		// retry and keep progress for the user to handle.
		const maxRetries = 2
		var result *upstream.FarmResult
		var err error
		retries := 0
		heartbeats := 0
		attemptCreds := creds
		for {
			attemptCtx, attemptCancel := context.WithTimeout(runCtx, time.Duration(task.Total-task.Done+10)*time.Minute)
			var next *upstream.Credentials
			result, next, err = s.client.FarmSession(attemptCtx, attemptCreds, task, func(done, total int, msg string) {
				heartbeats++
				// Persist the checkpoint on every heartbeat (30s) at 0.5-minute granularity for
				// resume and page progress; log about once every 5 minutes to keep long
				// sessions from flooding the retained run logs.
				if err := store.SaveReadingRunState(s.db, vid, today, fmt.Sprintf("正在阅读%s%.1f/%d 分钟", book, float64(done)*0.5, total/2), &store.RunProgress{BookID: task.BookID, Done: done, Total: total}); err != nil {
					s.logf("error", "farm", vid, "阅读进度保存失败: %v", err)
				}
				if heartbeats == 1 || heartbeats%10 == 0 {
					s.logf("info", "farm", vid, "正在阅读%s%.1f/%d 分钟", book, float64(done)*0.5, total/2)
				}
			}, ctrl)
			attemptCancel()
			if next != nil {
				// Credentials may have rotated mid-session (persisted via OnRefresh): retries
				// use the latest generation instead of forcing a possibly consumed
				// refreshToken from the start.
				attemptCreds = next
			}
			if err == nil || retries >= maxRetries || ctrl.Stopped() || runCtx.Err() != nil {
				break
			}
			retries++
			task.Done = result.Done // keep recorded progress and resume
			note := fmt.Sprintf("%s会话失败(%s),5 分钟后第 %d/%d 次重试", book, err, retries, maxRetries)
			s.logf("warn", "farm", vid, "%s", note)
			_ = store.SaveReadingRunState(s.db, vid, today, note, &store.RunProgress{BookID: task.BookID, Done: task.Done, Total: task.Total})
			select {
			case <-runCtx.Done():
				// Stopped during the wait or service shutdown: fall through to the existing
				// finalization branches below.
			case <-time.After(5 * time.Minute):
			}
		}
		minutesText := fmt.Sprintf("%.1f 分钟", float64(result.Done)*0.5)
		status := fmt.Sprintf("%s完成:阅读 %s", book, minutesText)
		level := "info"
		switch {
		case ctrl.Stopped():
			status = fmt.Sprintf("%s已停止(已记 %s)", book, minutesText)
			level = "warn"
		case err != nil:
			status = fmt.Sprintf("%s失败(已重试 %d 次):%v", book, retries, err)
			level = "error"
		case result.Err != "":
			status = fmt.Sprintf("%s中断(已记 %s):%s", book, minutesText, result.Err)
			level = "warn"
		}
		if s.ctx.Err() != nil && !ctrl.Stopped() {
			return
		}
		if err := store.SaveReadingRunState(s.db, vid, today, status, nil); err != nil {
			s.logf("error", "farm", vid, "阅读结果保存失败: %v", err)
		}
		s.logf(level, "farm", vid, "%s", status)
		// Push notifications on completion and failure; sessions stopped by the user are not notified.
		switch {
		case ctrl.Stopped():
		case err != nil:
			s.notifyFarmResult(vid, "error", "阅读会话失败",
				fmt.Sprintf("%s自动阅读失败(已重试 %d 次):%v;明日将自动重试", book, retries, err))
		case result.Err != "":
			// The checkpoint is cleared during finalization: the day counts as finished, so a
			// new run starts from zero, matching the message.
			s.notifyFarmResult(vid, "warn", "阅读中断",
				fmt.Sprintf("%s记录 %s 后中断:%s;当日任务结束,再次执行将重新计时", book, minutesText, result.Err))
		default:
			body := fmt.Sprintf("%s\n已阅读 %s", s.readingBookTitle(vid, task.BookID), minutesText)
			// When the account has a weekly reward preference, append this week's reward
			// status to the same push (single query).
			if reward := s.weeklyRewardSummary(vid); reward != "" {
				body += "\n\n本周奖励:\n" + reward
			}
			s.notifyFarmResult(vid, "info", "今日阅读完成", body)
		}
	}()
	return nil
}

// ResumeInterrupted resumes only today's unfinished sessions left by an abnormal process exit
// at service startup. Sessions stopped by the user or reported as failed clear the checkpoint
// and count as finished for the day.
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
		s.logf("info", "farm", cfg.Vid, "《%s》续跑上次未完成的阅读会话(已完成 %.1f/%.1f 分钟)",
			s.readingBookTitle(cfg.Vid, bookID), float64(done)*0.5, float64(total)*0.5)
		if err := s.startFarm(cfg.Vid, upstream.FarmTask{BookID: bookID, Done: done, Total: total}, toUpstream(c)); err != nil && !errors.Is(err, errFarmAlreadyRunning) {
			s.logf("error", "farm", cfg.Vid, "续跑阅读任务失败: %v", err)
		}
	}
}

// handleReadingStop terminates an in-progress reading session. Time already reported is
// recorded by the service and not rolled back; the day's schedule counts as done and runs
// again at the scheduled time tomorrow.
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

// StartFarmScheduler starts the daily scheduling loop: every 30 seconds it scans accounts
// with reading challenges enabled and starts a session when the day's run time has passed and
// no run has happened yet. Missed times (e.g. the process starts at noon for a schedule in
// the early morning) are caught up after startup.
func (s *Server) StartFarmScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.tickFarm(ctx)
			}
		}
	}()
}

func (s *Server) tickFarm(ctx context.Context) {
	cfgs, err := store.ListEnabledReadingConfigs(s.db)
	if err != nil {
		s.logf("error", "farm", "", "读取配置失败: %v", err)
		return
	}
	now := time.Now()
	today := now.Format("2006-01-02")
	nowHM := now.Format("15:04")
	for _, cfg := range cfgs {
		if ctx.Err() != nil {
			return
		}
		// Skip accounts with a session in progress (e.g. one that has not finalized across
		// midnight): the trigger path would fail anyway (errFarmAlreadyRunning), so skipping
		// early avoids pointless queries and logs every 30 seconds.
		if s.farmRunning(cfg.Vid) {
			continue
		}
		if cfg.LastRunDate == today {
			continue
		}
		if nowHM < cfg.RunAt {
			continue
		}
		// Already-read-today check: if read, do not read on the user's behalf; query failure
		// counts as unread and proceeds (fail-open).
		if s.readingSkipIfReadOn(cfg.Vid) {
			if sec, ok := s.todayAlreadyRead(ctx, cfg.Vid); ok && sec >= todayReadSkipMinSeconds {
				status := fmt.Sprintf("今日已阅读 %.1f 分钟,跳过自动阅读", float64(sec)/60)
				// Mark the day handled; otherwise every 30-second scan repeats the query and
				// this status write.
				if err := store.SaveReadingRunState(s.db, cfg.Vid, today, status, nil); err != nil {
					s.logf("error", "farm", cfg.Vid, "保存调度状态失败: %v", err)
				}
				s.logf("info", "farm", cfg.Vid, "%s", status)
				continue
			}
		}
		bookIDs := cfg.BookIDs
		if len(bookIDs) == 0 {
			// No book list selected: pick a random book from the shelf (changes daily, fetched live).
			// A failed fetch or empty shelf is a persistent state; mark the day handled,
			// otherwise every 30-second scan repeats the request and warning.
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
		s.logf("info", "farm", cfg.Vid, "调度器触发每日阅读:%s(计划 %s,目标 %.1f 分钟)",
			"《"+s.readingBookTitle(cfg.Vid, task.BookID)+"》", cfg.RunAt, float64(task.Total)*0.5)
		if err := s.startFarm(cfg.Vid, task, toUpstream(c)); err != nil {
			if !errors.Is(err, errFarmAlreadyRunning) {
				s.logf("error", "farm", cfg.Vid, "启动阅读任务失败: %v", err)
			}
			continue
		}
	}
}

func resumeNote(done int) string {
	if done > 0 {
		return fmt.Sprintf("(续跑,已完成 %.1f 分钟)", float64(done)*0.5)
	}
	return ""
}

// Close ends background reading sessions first, preserves checkpoints, and only then lets the
// caller close the database.
func (s *Server) Close() {
	s.farmMu.Lock()
	s.closing = true
	s.cancel()
	s.farmMu.Unlock()
	s.farmWG.Wait()
}
