package web

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

const (
	sessionTTL       = 15 * time.Minute
	maxLoginSessions = 5
)

var errTooManyLogins = errors.New("登录会话过多,请稍后再试")

type loginSession struct {
	confirmURL string
	qrPNG      []byte
	status     string // pending | scanned | success | expired | declined | canceled | error
	errMsg     string
	creds      *upstream.Credentials
	createdAt  time.Time
	cancel     context.CancelFunc
	ready      chan struct{}
	readyOnce  sync.Once
}

func (s *loginSession) signalReady() {
	if s.ready != nil {
		s.readyOnce.Do(func() { close(s.ready) })
	}
}

type loginManager struct {
	mu        sync.Mutex
	sessions  map[string]*loginSession
	db        *sql.DB
	client    *upstream.Client
	parentCtx context.Context
	wg        sync.WaitGroup
}

func newLoginManager(db *sql.DB, client *upstream.Client) *loginManager {
	return &loginManager{sessions: map[string]*loginSession{}, db: db, client: client}
}

func sessionInFlight(status string) bool {
	return status == "pending" || status == "scanned"
}

func (m *loginManager) baseCtx() context.Context {
	if m.parentCtx != nil {
		return m.parentCtx
	}
	return context.Background()
}

func (m *loginManager) start() (string, error) {
	m.gc()
	id, err := newSessionID()
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancel(m.baseCtx())
	sess := &loginSession{
		status:    "pending",
		createdAt: time.Now(),
		cancel:    cancel,
		ready:     make(chan struct{}),
	}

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
		return "", errTooManyLogins
	}
	m.sessions[id] = sess
	m.wg.Add(1)
	m.mu.Unlock()

	go func() {
		defer m.wg.Done()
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
	return loginSession{
		confirmURL: sess.confirmURL, status: sess.status, errMsg: sess.errMsg,
		creds: sess.creds, createdAt: sess.createdAt,
	}, true
}

// qrPNG returns the cached QR PNG bytes, encoding once on first fetch.
func (m *loginManager) qrPNG(id string) ([]byte, bool, error) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	if !ok || sess.confirmURL == "" {
		m.mu.Unlock()
		return nil, false, nil
	}
	if len(sess.qrPNG) > 0 {
		png := sess.qrPNG
		m.mu.Unlock()
		return png, true, nil
	}
	url := sess.confirmURL
	m.mu.Unlock()

	png, err := qrcode.Encode(url, qrcode.Medium, 360)
	if err != nil {
		return nil, true, err
	}
	m.mu.Lock()
	if s, ok := m.sessions[id]; ok && len(s.qrPNG) == 0 {
		s.qrPNG = png
	}
	m.mu.Unlock()
	return png, true, nil
}

// waitQR blocks via channel notification until the QR URL is ready, the session finishes,
// timeout elapses, or ctx cancels (zero polling timers).
func (m *loginManager) waitQR(ctx context.Context, id string, timeout time.Duration) error {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	if !ok {
		m.mu.Unlock()
		return errors.New("登录会话不存在")
	}
	if sess.ready == nil {
		sess.ready = make(chan struct{})
	}
	readyCh := sess.ready
	confirmURL, status, errMsg := sess.confirmURL, sess.status, sess.errMsg
	m.mu.Unlock()

	if confirmURL != "" {
		return nil
	}
	if !sessionInFlight(status) {
		return errors.New(errMsg)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-readyCh:
		s, ok := m.get(id)
		if !ok {
			return errors.New("登录会话不存在")
		}
		if s.confirmURL != "" {
			return nil
		}
		if s.errMsg != "" {
			return errors.New(s.errMsg)
		}
		return errors.New("二维码生成失败")
	case <-timer.C:
		return errors.New("二维码生成超时")
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *loginManager) setConfirmURL(id, url string) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	if ok {
		sess.confirmURL = url
		sess.signalReady()
	}
	m.mu.Unlock()
}

func (m *loginManager) setStatus(id, status string) {
	m.mu.Lock()
	if sess, ok := m.sessions[id]; ok {
		sess.status = status
	}
	m.mu.Unlock()
}

func (m *loginManager) finish(id string, creds *upstream.Credentials, err error) {
	m.mu.Lock()
	sess, ok := m.sessions[id]
	m.mu.Unlock()
	if !ok {
		return
	}

	fail := func(status, msg string) {
		m.mu.Lock()
		sess.status, sess.errMsg = status, msg
		sess.signalReady()
		m.mu.Unlock()
		if status == "error" && m.db != nil {
			store.AddLog(m.db, "error", "auth", "", "扫码登录失败: "+msg)
		}
	}

	switch {
	case err == nil:
		record := &store.Credential{
			Vid: creds.Vid, RefreshToken: creds.RefreshToken,
			DeviceID: creds.DeviceID, AccessToken: creds.AccessToken,
		}
		if dbErr := store.Save(m.db, record); dbErr != nil {
			fail("error", "凭据写入数据库失败: "+dbErr.Error())
			return
		}
		store.AddLog(m.db, "info", "auth", creds.Vid, "扫码登录成功,凭据已更新")
		m.wg.Add(1)
		go func() {
			defer m.wg.Done()
			m.warmDetails(record)
		}()
		m.mu.Lock()
		sess.status = "success"
		sess.creds = creds
		sess.signalReady()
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

func (m *loginManager) warmDetails(record *store.Credential) {
	ctx, cancel := context.WithTimeout(m.baseCtx(), 30*time.Second)
	defer cancel()
	d, err := m.client.Details(ctx, toUpstream(record))
	if err != nil {
		return
	}
	persistDetails(m.db, record.Vid, d)
}

func (m *loginManager) cancel(id string) {
	m.mu.Lock()
	if sess, ok := m.sessions[id]; ok && sess.cancel != nil {
		sess.cancel()
	}
	m.mu.Unlock()
}

func (m *loginManager) close() {
	m.mu.Lock()
	for _, sess := range m.sessions {
		if sess.cancel != nil {
			sess.cancel()
		}
	}
	m.mu.Unlock()
	m.wg.Wait()
}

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
