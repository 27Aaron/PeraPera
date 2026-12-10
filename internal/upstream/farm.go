// Reading sessions: pick a book from the shelf per configuration and advance
// simulated reading with 30-second heartbeats. On heartbeat failure, renew
// automatically (re-bridge the web session, then refresh mobile credentials if
// needed) and continue.
package upstream

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	farmHeartbeatSeconds    = 30 // interval and reported duration per heartbeat; the server credits 0.5 minutes
	farmMaxConsecutiveFails = 3  // consecutive-failure limit; the session aborts beyond this
)

// FarmControl lets callers mark an in-progress reading session as stopped.
// The zero value is unusable; create one with NewFarmControl. It is safe for
// concurrent use. Actual exit is driven by canceling the session ctx; this type
// only distinguishes a user stop from an abnormal interruption.
type FarmControl struct {
	mu      sync.Mutex
	stopped bool
}

func NewFarmControl() *FarmControl {
	return &FarmControl{}
}

// Stop marks the session as stopped by the user.
func (fc *FarmControl) Stop() {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	fc.stopped = true
}

func (fc *FarmControl) Stopped() bool {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.stopped
}

// FarmResult summarizes one reading session.
// Done is the number of successfully credited heartbeats (including the resume
// offset); duration = Done * 0.5 minutes.
type FarmResult struct {
	BookID string
	Done   int
	Total  int
	Err    string
}

type FarmProgress func(heartbeats, total int, msg string)

// FarmTask describes a reading session: which book, total heartbeats, and how
// many are already done. Done > 0 means resume from the previous interruption point.
type FarmTask struct {
	BookID string
	Done   int
	Total  int
}

// PickBook picks a random book from the list (for the daily random-book use case).
func PickBook(bookIDs []string) string {
	if len(bookIDs) == 0 {
		return ""
	}
	return bookIDs[randIntn(len(bookIDs))]
}

// NewFarmTask creates a fresh task from a book list and a duration in minutes.
func NewFarmTask(bookIDs []string, minutes int) FarmTask {
	if minutes <= 0 {
		minutes = 30
	}
	return FarmTask{BookID: PickBook(bookIDs), Total: minutes * 2}
}

// FarmSession runs one reading session for the given task.
// If the Cookie expires mid-session it renews automatically (re-bridge, and
// refresh mobile credentials when needed) and continues.
// The returned next is the credential in use when the session ended; any
// rotation was already persisted via OnRefresh at refresh time.
// ctrl may be nil (e.g. in CLI use); when non-nil, callers can mark a stop.
func (c *Client) FarmSession(ctx context.Context, creds *Credentials, task FarmTask, onProgress FarmProgress, ctrl *FarmControl) (*FarmResult, *Credentials, error) {
	if task.BookID == "" {
		return &FarmResult{Done: task.Done, Total: task.Total}, nil, errors.New("未选择要阅读的书籍")
	}
	if task.Total <= task.Done {
		return &FarmResult{BookID: task.BookID, Done: task.Done, Total: task.Total}, nil, nil
	}
	result := &FarmResult{BookID: task.BookID, Done: task.Done, Total: task.Total}

	cookie, active, err := c.webSession(ctx, creds)
	if err != nil {
		result.Err = err.Error()
		return result, active, err
	}

	chapters, err := c.ChapterUIDs(ctx, cookie, result.BookID)
	if err != nil {
		cookie, active, err = c.renewSession(ctx, active, cookie)
		if err == nil {
			chapters, err = c.ChapterUIDs(ctx, cookie, result.BookID)
		}
		if errors.Is(err, ErrSessionExpired) {
			// The first renewal level may only be a "bridge false success"; actually
			// refresh credentials and bridge again, as explained in initReader.
			cookie, active, err = c.refreshAndBridge(ctx, active)
			if err == nil {
				chapters, err = c.ChapterUIDs(ctx, cookie, result.BookID)
			}
		}
		if err != nil {
			result.Err = err.Error()
			return result, active, err
		}
	}
	chapterPos := randIntn(len(chapters))
	chapterUID := chapters[chapterPos]
	offset := randIntn(600)
	percent := 0
	cookie, active, reader, err := c.initReader(ctx, cookie, active, result.BookID, chapterUID, offset, percent)
	if err != nil {
		result.Err = err.Error()
		return result, active, err
	}
	consecutiveFails := 0

	for result.Done < task.Total {
		if result.Done > task.Done {
			if err := sleepCtx(ctx, farmHeartbeatSeconds*time.Second); err != nil {
				result.Err = "已取消"
				return result, active, nil
			}
		}
		var hasSync bool
		hasSync, cookie, active, reader, err = c.readWithRecovery(ctx, cookie, active, reader, result.BookID, chapterUID, offset, percent)
		counted := err == nil && hasSync
		if !counted {
			if ctx.Err() != nil {
				result.Err = "已取消"
				return result, active, nil
			}
			consecutiveFails++
			if consecutiveFails >= farmMaxConsecutiveFails {
				reason := "服务端未记账"
				if err != nil {
					reason = err.Error()
				}
				result.Err = fmt.Sprintf("连续 %d 次上报失败,中止: %s", consecutiveFails, reason)
				return result, active, nil
			}
			if sleepErr := sleepCtx(ctx, 5*time.Second); sleepErr != nil {
				result.Err = "已取消"
				return result, active, nil
			}
			continue
		}
		consecutiveFails = 0
		result.Done++
		if onProgress != nil {
			onProgress(result.Done, task.Total, fmt.Sprintf("已阅读 %.1f 分钟", float64(result.Done)*0.5))
		}

		// Advance the reading position: move the offset within the chapter; past
		// the chapter length, turn to the next chapter.
		offset += 200 + randIntn(400)
		percent = offset / 18
		if percent > 99 {
			percent = 99
		}
		if offset > 1800 {
			chapterPos = (chapterPos + 1) % len(chapters)
			chapterUID = chapters[chapterPos]
			offset = randIntn(300)
			percent = 0
		}
	}
	return result, active, nil
}

// readWithRecovery centralizes session recovery for reading heartbeats so the
// various failure paths behave consistently.
func (c *Client) readWithRecovery(ctx context.Context, cookie string, active *Credentials, reader *ReaderSession, bookID string, chapterUID, offset, percent int) (bool, string, *Credentials, *ReaderSession, error) {
	read := func() (bool, error) {
		return c.readHeartbeat(ctx, cookie, reader, bookID, chapterUID, offset, percent, farmHeartbeatSeconds)
	}
	hasSync, err := read()
	recover := func() {
		cookie, active, err = c.renewSession(ctx, active, cookie)
		if err == nil {
			reader, err = c.readInit(ctx, cookie, bookID, chapterUID, offset, percent)
			if err == nil {
				hasSync, err = read()
			}
		}
		if errors.Is(err, ErrSessionExpired) {
			cookie, active, err = c.refreshAndBridge(ctx, active)
			if err == nil {
				reader, err = c.readInit(ctx, cookie, bookID, chapterUID, offset, percent)
				if err == nil {
					hasSync, err = read()
				}
			}
		}
	}
	if errors.Is(err, ErrSessionExpired) {
		recover()
	}
	if err == nil && !hasSync {
		if _, cerr := c.ChapterUIDs(ctx, cookie, bookID); cerr == nil {
			hasSync, err = read()
		}
	}
	if err == nil && !hasSync {
		recover()
	}
	return hasSync, cookie, active, reader, err
}

// webSession obtains a web session Cookie; if the mobile credentials are
// expired, it refreshes first and then bridges. The returned active credential
// corresponds to the Cookie (for later renewal) and is the input itself when no
// rotation occurred.
func (c *Client) webSession(ctx context.Context, creds *Credentials) (string, *Credentials, error) {
	cookie, err := c.WebCookie(ctx, creds)
	if err == nil {
		// Must return non-nil credentials: mid-session renewal needs them to re-bridge.
		return cookie, creds, nil
	}
	if !errors.Is(err, ErrSessionExpired) {
		// A failed bridge does not necessarily mean expired credentials, so try
		// the refresh path once too.
		next, rerr := c.Refresh(ctx, creds)
		if rerr != nil {
			// A failed renewal may be the terminal "rescan required" state; expose
			// it together with the transient bridge error, since reporting only the
			// latter would mislead troubleshooting.
			return "", creds, fmt.Errorf("桥接网页会话失败: %w;续期亦失败: %v", err, rerr)
		}
		cookie, err = c.WebCookie(ctx, next)
		if err != nil {
			return "", next, fmt.Errorf("桥接网页会话失败: %w", err)
		}
		return cookie, next, nil
	}
	next, rerr := c.Refresh(ctx, creds)
	if rerr != nil {
		return "", creds, fmt.Errorf("凭据过期且续期失败: %w", rerr)
	}
	cookie, err = c.WebCookie(ctx, next)
	if err != nil {
		return "", next, fmt.Errorf("续期后桥接仍失败: %w", err)
	}
	return cookie, next, nil
}

// renewSession handles a session dying mid-heartbeat: re-bridge, and if that
// fails, refresh mobile credentials and bridge again.
func (c *Client) renewSession(ctx context.Context, active *Credentials, cookie string) (string, *Credentials, error) {
	if cookie != "" {
		if renewed, err := c.RenewWebCookie(ctx, cookie); err == nil {
			return renewed, active, nil
		}
	}
	return c.webSession(ctx, active)
}

// refreshAndBridge refreshes mobile credentials and immediately establishes a
// web session with them. Used when the bridge endpoint itself succeeds but
// later authenticated requests reject the resulting Cookie.
func (c *Client) refreshAndBridge(ctx context.Context, active *Credentials) (string, *Credentials, error) {
	next, err := c.Refresh(ctx, active)
	if err != nil {
		return "", active, fmt.Errorf("凭据过期且续期失败: %w", err)
	}
	cookie, err := c.WebCookie(ctx, next)
	if err != nil {
		return "", next, fmt.Errorf("续期后桥接仍失败: %w", err)
	}
	return cookie, next, nil
}

// initReader establishes a reading session; on failure it recovers in two levels
// (renew the existing Cookie, then refresh mobile credentials and re-bridge).
// The returned credentials may have been rotated, so callers must keep using them.
//
// The second level is needed because the bridge endpoint
// /web/login/session/init also returns success and issues correctly formatted
// Cookies for expired mobile credentials (observed against the live service);
// the first level, renewSession, only obtains a dead Cookie that later
// authentication always rejects. The heartbeat path is covered by
// readWithRecovery; the startup path previously had only the first level and
// ended immediately with "session expired" when credentials happened to be
// invalid at startup (failure within seconds, without rotating credentials).
func (c *Client) initReader(ctx context.Context, cookie string, active *Credentials, bookID string, chapterUID, offset, percent int) (string, *Credentials, *ReaderSession, error) {
	reader, err := c.readInit(ctx, cookie, bookID, chapterUID, offset, percent)
	if err == nil || !errors.Is(err, ErrSessionExpired) {
		return cookie, active, reader, err
	}
	cookie, active, err = c.renewSession(ctx, active, cookie)
	if err == nil {
		if reader, err = c.readInit(ctx, cookie, bookID, chapterUID, offset, percent); err == nil {
			return cookie, active, reader, nil
		}
	}
	if errors.Is(err, ErrSessionExpired) {
		cookie, active, err = c.refreshAndBridge(ctx, active)
		if err == nil {
			reader, err = c.readInit(ctx, cookie, bookID, chapterUID, offset, percent)
		}
	}
	return cookie, active, reader, err
}
