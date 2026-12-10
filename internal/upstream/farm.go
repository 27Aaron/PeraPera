// Reading sessions: advance simulated reading with 30-second heartbeats and
// two-level session recovery (web renewal/bridge, then mobile refresh + bridge).
package upstream

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

const (
	farmHeartbeatSeconds    = 30
	farmMaxConsecutiveFails = 3
)

// FarmControl distinguishes a user-initiated stop from an abnormal interruption.
type FarmControl struct {
	stopped atomic.Bool
}

func NewFarmControl() *FarmControl { return &FarmControl{} }
func (fc *FarmControl) Stop()      { fc.stopped.Store(true) }
func (fc *FarmControl) Stopped() bool {
	return fc.stopped.Load()
}

type FarmResult struct {
	BookID string
	Done   int
	Total  int
	Err    string
}

type FarmProgress func(heartbeats, total int, msg string)

type FarmTask struct {
	BookID string
	Done   int
	Total  int
}

func PickBook(bookIDs []string) string {
	if len(bookIDs) == 0 {
		return ""
	}
	return bookIDs[randIntn(len(bookIDs))]
}

func NewFarmTask(bookIDs []string, minutes int) FarmTask {
	if minutes <= 0 {
		minutes = 30
	}
	return FarmTask{BookID: PickBook(bookIDs), Total: minutes * 2}
}

// FarmSession runs one reading session for the given task.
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

	var chapters []int
	cookie, active, err = c.withWebRecovery(ctx, cookie, active, true, func(ck string) error {
		var cerr error
		chapters, cerr = c.ChapterUIDs(ctx, ck, result.BookID)
		return cerr
	})
	if err != nil {
		result.Err = err.Error()
		return result, active, err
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
	needIntervalWait := false
	for result.Done < task.Total {
		if needIntervalWait {
			if err := sleepCtx(ctx, farmHeartbeatSeconds*time.Second); err != nil {
				result.Err = "已取消"
				return result, active, nil
			}
		}
		var hasSync bool
		hasSync, cookie, active, reader, err = c.readWithRecovery(ctx, cookie, active, reader, result.BookID, chapterUID, offset, percent)
		if err != nil || !hasSync {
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
			needIntervalWait = false
			if sleepCtx(ctx, 5*time.Second) != nil {
				result.Err = "已取消"
				return result, active, nil
			}
			continue
		}
		consecutiveFails = 0
		needIntervalWait = true
		result.Done++
		if onProgress != nil {
			onProgress(result.Done, task.Total, fmt.Sprintf("已阅读 %.1f 分钟", float64(result.Done)*0.5))
		}
		offset += 200 + randIntn(400)
		percent = min(offset/18, 99)
		if offset > 1800 {
			chapterPos = (chapterPos + 1) % len(chapters)
			chapterUID = chapters[chapterPos]
			offset = randIntn(300)
			percent = 0
		}
	}
	return result, active, nil
}

// withWebRecovery executes op and, on failure, runs two-level recovery:
// (1) renewSession (web renewal or re-bridge), and if still ErrSessionExpired,
// (2) refreshAndBridge (mobile token refresh + fresh bridge).
// When recoverAnyErr is false, recovery triggers only on ErrSessionExpired.
func (c *Client) withWebRecovery(ctx context.Context, cookie string, active *Credentials, recoverAnyErr bool, op func(cookie string) error) (string, *Credentials, error) {
	err := op(cookie)
	if err == nil || ctx.Err() != nil {
		return cookie, active, err
	}
	if !recoverAnyErr && !errors.Is(err, ErrSessionExpired) {
		return cookie, active, err
	}
	cookie, active, err = c.renewSession(ctx, active, cookie)
	if err == nil {
		err = op(cookie)
	}
	if errors.Is(err, ErrSessionExpired) && ctx.Err() == nil {
		cookie, active, err = c.refreshAndBridge(ctx, active)
		if err == nil {
			err = op(cookie)
		}
	}
	return cookie, active, err
}

func (c *Client) initReader(ctx context.Context, cookie string, active *Credentials, bookID string, chapterUID, offset, percent int) (string, *Credentials, *ReaderSession, error) {
	var reader *ReaderSession
	cookie, active, err := c.withWebRecovery(ctx, cookie, active, false, func(ck string) error {
		r, rerr := c.readInit(ctx, ck, bookID, chapterUID, offset, percent)
		if rerr == nil {
			reader = r
		}
		return rerr
	})
	return cookie, active, reader, err
}

func (c *Client) readWithRecovery(ctx context.Context, cookie string, active *Credentials, reader *ReaderSession, bookID string, chapterUID, offset, percent int) (bool, string, *Credentials, *ReaderSession, error) {
	// If a previous recovery failed during readInit, re-initialize reader before sending heartbeat.
	if reader == nil {
		var err error
		cookie, active, reader, err = c.initReader(ctx, cookie, active, bookID, chapterUID, offset, percent)
		if err != nil {
			return false, cookie, active, nil, err
		}
	}
	read := func(ck string, r *ReaderSession) (bool, error) {
		return c.readHeartbeat(ctx, ck, r, bookID, chapterUID, offset, percent, farmHeartbeatSeconds)
	}
	recovered := false
	recover := func() (bool, error) {
		recovered = true
		tryWith := func(ck string) (bool, error) {
			nextReader, ierr := c.readInit(ctx, ck, bookID, chapterUID, offset, percent)
			if ierr != nil {
				return false, ierr
			}
			reader = nextReader
			return read(ck, reader)
		}
		var hasSync bool
		var rerr error
		cookie, active, rerr = c.renewSession(ctx, active, cookie)
		if rerr == nil {
			hasSync, rerr = tryWith(cookie)
		}
		if errors.Is(rerr, ErrSessionExpired) && ctx.Err() == nil {
			cookie, active, rerr = c.refreshAndBridge(ctx, active)
			if rerr == nil {
				hasSync, rerr = tryWith(cookie)
			}
		}
		return hasSync, rerr
	}

	hasSync, err := read(cookie, reader)
	if errors.Is(err, ErrSessionExpired) && ctx.Err() == nil {
		hasSync, err = recover()
	}
	if err == nil && !hasSync && ctx.Err() == nil {
		if _, cerr := c.ChapterUIDs(ctx, cookie, bookID); cerr == nil {
			hasSync, err = read(cookie, reader)
		}
	}
	if err == nil && !hasSync && !recovered && ctx.Err() == nil {
		hasSync, err = recover()
	}
	return hasSync, cookie, active, reader, err
}

func (c *Client) webSession(ctx context.Context, creds *Credentials) (string, *Credentials, error) {
	cookie, err := c.WebCookie(ctx, creds)
	if err == nil {
		return cookie, creds, nil
	}
	if ctx.Err() != nil {
		return "", creds, err
	}
	if errors.Is(err, ErrSessionExpired) {
		return c.refreshAndBridge(ctx, creds)
	}
	next, rerr := c.Refresh(ctx, creds)
	if rerr != nil {
		return "", creds, fmt.Errorf("桥接网页会话失败: %w;续期亦失败: %v", err, rerr)
	}
	cookie, err = c.WebCookie(ctx, next)
	if err != nil {
		return "", next, fmt.Errorf("桥接网页会话失败: %w", err)
	}
	return cookie, next, nil
}

func (c *Client) renewSession(ctx context.Context, active *Credentials, cookie string) (string, *Credentials, error) {
	if cookie != "" {
		if renewed, err := c.RenewWebCookie(ctx, cookie); err == nil {
			return renewed, active, nil
		}
	}
	return c.webSession(ctx, active)
}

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
