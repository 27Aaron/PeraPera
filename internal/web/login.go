package web

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

// sessionTTL is how long a login session is kept in memory: it covers the 5-minute scan
// window and leaves the frontend enough time to read the final state.
const sessionTTL = 15 * time.Minute

// maxLoginSessions limits concurrently in-flight (unfinished) scan sessions: each session
// backs a long-polling goroutine against the service, and this caps resource amplification
// in open-listening mode. Finished sessions are kept until sessionTTL so the frontend can
// read the final state, but do not occupy a slot; otherwise repeatedly refreshing the QR
// code or adding several accounts quickly would lock users out for 15 minutes.
const maxLoginSessions = 5

// loginSession represents an in-progress QR login; the account identity is unknown before
// scanning, then located by creds.Vid after confirmation.
type loginSession struct {
	confirmURL string
	status     string // pending | scanned | success | expired | declined | canceled | error
	errMsg     string
	creds      *upstream.Credentials
	createdAt  time.Time
	cancel     context.CancelFunc
}

// loginManager manages concurrent login sessions: each session runs the scan flow in a
// background goroutine, and the frontend renders progress by polling session state.
type loginManager struct {
	mu       sync.Mutex
	sessions map[string]*loginSession
	db       *sql.DB
	client   *upstream.Client
}

func newLoginManager(db *sql.DB, client *upstream.Client) *loginManager {
	return &loginManager{sessions: map[string]*loginSession{}, db: db, client: client}
}

// sessionInFlight reports that the scan has no final result yet and its long-poll still holds resources.
func sessionInFlight(status string) bool {
	return status == "pending" || status == "scanned"
}

func (m *loginManager) start() (string, error) {
	m.gc()
	id, err := newSessionID()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(context.Background())
	sess := &loginSession{
		status:    "pending",
		createdAt: time.Now(),
		cancel:    cancel,
	}

	// The slot check and registration must happen under the same lock: releasing before
	// inserting lets concurrent requests exceed the limit together.
	m.mu.Lock()
	inFlight := 0
	for _, existing := range m.sessions {
		if sessionInFlight(existing.status) {
			inFlight++
		}
	}
	if inFlight >= maxLoginSessions {
		m.mu.Unlock()
		cancel()
		return "", errors.New("登录会话过多,请稍后再试")
	}
	m.sessions[id] = sess
	m.mu.Unlock()

	go func() {
		defer cancel()
		creds, err := m.client.Login(ctx, "",
			func(confirmURL string) { m.setConfirmURL(id, confirmURL) },
			func(string) { m.setStatus(id, "scanned") })
		m.finish(id, creds, err)
	}()
	return id, nil
}

func (m *loginManager) get(id string) (loginSession, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[id]
	if !ok {
		return loginSession{}, false
	}
	return *sess, true
}

// waitQR blocks until the QR link is ready (ticket and qrconnect take a few hundred
// milliseconds of network round trips), or until the session reaches a terminal state or
// times out. Once ready, the qr_url the caller receives is guaranteed to load.
func (m *loginManager) waitQR(ctx context.Context, id string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		sess, ok := m.get(id)
		if !ok {
			return errors.New("登录会话不存在")
		}
		if sess.confirmURL != "" {
			return nil
		}
		switch sess.status {
		case "pending", "scanned":
			// The QR code is not ready yet; keep waiting.
		default:
			return errors.New(sess.errMsg)
		}
		if time.Now().After(deadline) {
			return errors.New("二维码生成超时")
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		}
	}
}

func (m *loginManager) setConfirmURL(id, url string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sess, ok := m.sessions[id]; ok {
		sess.confirmURL = url
	}
}

func (m *loginManager) setStatus(id, status string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sess, ok := m.sessions[id]; ok {
		sess.status = status
	}
}

// finish finalizes a login: persist to the database and mark the final status.
// All status writes happen under the lock, mutually exclusive with reads in get.
func (m *loginManager) finish(id string, creds *upstream.Credentials, err error) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	m.mu.Unlock()
	if !ok {
		return
	}

	fail := func(status, msg string) {
		m.mu.Lock()
		defer m.mu.Unlock()
		sess.status, sess.errMsg = status, msg
		if status == "error" {
			store.AddLog(m.db, "error", "auth", "", "扫码登录失败: "+msg)
		}
	}

	switch {
	case err == nil:
		// Accounts are keyed by vid: scanning the same account again idempotently updates the same record.
		record := &store.Credential{
			Vid:          creds.Vid,
			RefreshToken: creds.RefreshToken,
			DeviceID:     creds.DeviceID,
			AccessToken:  creds.AccessToken,
		}
		if dbErr := store.Save(m.db, record); dbErr != nil {
			fail("error", "凭据写入数据库失败: "+dbErr.Error())
			return
		}
		// Credentials were already persisted, so a profile fetch failure does not affect the login result.
		store.AddLog(m.db, "info", "auth", creds.Vid, "扫码登录成功,凭据已更新")
		go m.warmDetails(record)
		m.mu.Lock()
		sess.status = "success"
		sess.creds = creds
		m.mu.Unlock()
	case errors.Is(err, upstream.ErrQRExpired):
		fail("expired", err.Error())
	case errors.Is(err, upstream.ErrQRDeclined):
		fail("declined", err.Error())
	case errors.Is(err, context.Canceled):
		fail("canceled", "登录已取消")
	default:
		fail("error", err.Error())
	}
}

// warmDetails asynchronously fetches details once after login (user info, membership card,
// shelf) and caches them so the details page opens instantly the first time. Failures are
// silent: the frontend "refresh data" action can force a fetch at any time.
func (m *loginManager) warmDetails(record *store.Credential) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	d, err := m.client.Details(ctx, toUpstream(record))
	if err != nil {
		return
	}
	persistDetails(m.db, record.Vid, d)
}

// cancel terminates a QR login: after the user closes the dialog or switches to a new QR
// code, the old session no longer needs to long-poll the service.
func (m *loginManager) cancel(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if sess, ok := m.sessions[id]; ok && sess.cancel != nil {
		sess.cancel()
	}
}

// gc removes expired sessions, freeing memory and canceling goroutines that are still polling.
func (m *loginManager) gc() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, sess := range m.sessions {
		if time.Since(sess.createdAt) > sessionTTL {
			if sess.cancel != nil {
				sess.cancel()
			}
			delete(m.sessions, id)
		}
	}
}

func newSessionID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}
