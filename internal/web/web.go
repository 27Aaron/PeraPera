// Package web provides account management, reading scheduler, and Web UI APIs.
package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"hash/fnv"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/upstream"
)

//go:embed static
var staticFiles embed.FS

// Server is the HTTP service for the Web UI.
type Server struct {
	db                 *sql.DB
	client             *upstream.Client
	logins             *loginManager
	username, password string
	sessionKey         []byte
	allowedHosts       []string
	farmMu             sync.Mutex
	farms              map[string]*farmSessionHandle
	challengeMu        sync.Mutex
	challengeBackoff   map[string]time.Time
	weeklyBlockMu      sync.Mutex
	weeklyBlocks       map[string]string
	loginMu            sync.Mutex
	loginFailures      int
	loginLockUntil     time.Time
	farmWG             sync.WaitGroup
	bgWG               sync.WaitGroup
	closing            bool
	ctx                context.Context
	cancel             context.CancelFunc
	version            versionCache
}

func New(db *sql.DB) *Server {
	client := upstream.NewClient()
	ctx, cancel := context.WithCancel(context.Background())
	key, err := loadOrCreateSessionKey(db)
	if err != nil {
		panic(err)
	}
	lm := newLoginManager(db, client)
	lm.parentCtx = ctx
	s := &Server{
		ctx: ctx, cancel: cancel, sessionKey: []byte(key),
		farms: map[string]*farmSessionHandle{}, weeklyBlocks: map[string]string{},
		db: db, client: client, logins: lm, allowedHosts: originAllowedHosts(),
		username: os.Getenv("PERAPERA_USERNAME"), password: os.Getenv("PERAPERA_PASSWORD"),
	}
	client.OnRefresh = s.persistRefreshed
	return s
}

func (s *Server) persistRefreshed(next *upstream.Credentials) {
	if err := store.UpdateTokens(s.db, next.Vid, next.AccessToken, next.RefreshToken, next.DeviceID); err != nil {
		s.logf("error", "auth", next.Vid, "续期凭据落库失败: %v", err)
		return
	}
	s.logf("info", "auth", next.Vid, "凭据已续期并落库")
}

// precomputedAsset stores immutable embedded content, its pre-gzipped form, and content ETag.
type precomputedAsset struct {
	raw         []byte
	gzipped     []byte
	version     string
	etag        string
	contentType string
}

var (
	staticAssetsOnce sync.Once
	staticAssets     map[string]*precomputedAsset
	appPageAsset     *precomputedAsset
	loginPageAsset   *precomputedAsset
	loginErrAsset    *precomputedAsset
)

var versionedAssetNames = []string{"font.css", "style.css", "app.js", "favicon.webp"}

func initStaticAssets() {
	staticAssetsOnce.Do(func() {
		staticAssets = make(map[string]*precomputedAsset, len(versionedAssetNames))
		for _, name := range versionedAssetNames {
			raw, _ := staticFiles.ReadFile("static/" + name)
			ct := mime.TypeByExtension(filepath.Ext(name))
			if ct == "" {
				ct = http.DetectContentType(raw)
			}
			compressible := strings.HasSuffix(name, ".css") || strings.HasSuffix(name, ".js")
			staticAssets[name] = buildAsset(raw, ct, compressible)
		}
		indexRaw, _ := staticFiles.ReadFile("static/index.html")
		appPageAsset = buildAsset([]byte(versionAssetURLsWith(string(indexRaw), staticAssets)), "text/html; charset=utf-8", true)
		loginPageAsset = buildAsset([]byte(versionAssetURLsWith(renderLoginHTML(""), staticAssets)), "text/html; charset=utf-8", true)
		loginErrAsset = buildAsset([]byte(versionAssetURLsWith(renderLoginHTML(`<div class="error" role="alert">账号或密码错误，请重试</div>`), staticAssets)), "text/html; charset=utf-8", true)
	})
}

func buildAsset(raw []byte, contentType string, compress bool) *precomputedAsset {
	h := fnv.New64a()
	_, _ = h.Write(raw)
	ver := strconv.FormatUint(h.Sum64(), 36)
	a := &precomputedAsset{
		raw:         raw,
		version:     ver,
		etag:        `"` + ver + `"`,
		contentType: contentType,
	}
	if compress && len(raw) > 256 {
		var buf bytes.Buffer
		if gw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression); err == nil {
			_, _ = gw.Write(raw)
			if gw.Close() == nil && buf.Len() < len(raw) {
				a.gzipped = buf.Bytes()
			}
		}
	}
	return a
}

func serveAsset(w http.ResponseWriter, r *http.Request, a *precomputedAsset) {
	w.Header().Set("etag", a.etag)
	if inm := r.Header.Get("If-None-Match"); inm != "" && strings.Contains(inm, a.etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("content-type", a.contentType)
	body := a.raw
	if len(a.gzipped) > 0 && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("content-encoding", "gzip")
		w.Header().Add("vary", "Accept-Encoding")
		body = a.gzipped
	}
	w.Header().Set("content-length", strconv.Itoa(len(body)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(body)
}

func assetVersion(name string) string {
	initStaticAssets()
	if a, ok := staticAssets[name]; ok {
		return a.version
	}
	h := fnv.New64a()
	if b, err := staticFiles.ReadFile("static/" + name); err == nil {
		_, _ = h.Write(b)
	}
	return strconv.FormatUint(h.Sum64(), 36)
}

func versionAssetURLsWith(html string, assets map[string]*precomputedAsset) string {
	for _, name := range versionedAssetNames {
		if a := assets[name]; a != nil {
			html = strings.ReplaceAll(html, `"/`+name+`"`, `"/`+name+`?v=`+a.version+`"`)
		}
	}
	return html
}

func versionAssetURLs(html string) string {
	initStaticAssets()
	return versionAssetURLsWith(html, staticAssets)
}

func versionedStatic(name string) http.HandlerFunc {
	initStaticAssets()
	asset := staticAssets[name]
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("v") == asset.version {
			w.Header().Set("cache-control", "public, max-age=31536000, immutable")
		}
		serveAsset(w, r, asset)
	}
}

func (s *Server) Handler() http.Handler {
	initStaticAssets()
	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic("web: embedded static missing: " + err.Error())
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("GET /{$}", s.handleAppPage)
	mux.HandleFunc("GET /index.html", s.handleAppPage)
	for _, name := range versionedAssetNames {
		mux.HandleFunc("GET /"+name, versionedStatic(name))
	}
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /readyz", s.handleReady)
	mux.HandleFunc("POST /login", s.handleLoginPost)
	mux.Handle("GET /", http.FileServerFS(sub))
	mux.HandleFunc("GET /api/accounts", s.handleListAccounts)
	mux.HandleFunc("DELETE /api/accounts/{vid}", s.handleDeleteAccount)
	mux.HandleFunc("PUT /api/accounts/{vid}/remark", s.handleUpdateRemark)
	mux.HandleFunc("POST /api/accounts/{vid}/refresh", s.handleRefreshAccount)
	mux.HandleFunc("POST /api/accounts/{vid}/profile", s.handleSyncProfile)
	mux.HandleFunc("GET /api/accounts/{vid}/details", s.handleAccountDetails)
	mux.HandleFunc("POST /api/accounts/{vid}/details", s.handleAccountDetails)
	mux.HandleFunc("GET /api/accounts/{vid}/weekly", s.handleWeeklyRewards)
	mux.HandleFunc("POST /api/accounts/{vid}/weekly/claim", s.handleWeeklyClaim)
	mux.HandleFunc("POST /api/accounts/{vid}/weekly/pref", s.handleWeeklyPref)
	mux.HandleFunc("GET /api/accounts/{vid}/balance", s.handleAccountBalance)
	mux.HandleFunc("GET /api/accounts/{vid}/challenge", s.handleChallengeDetail)
	mux.HandleFunc("GET /api/accounts/{vid}/challenge/history", s.handleChallengeHistory)
	mux.HandleFunc("POST /api/accounts/{vid}/challenge/join", s.handleChallengeJoin)
	mux.HandleFunc("POST /api/accounts/{vid}/challenge/auto-join", s.handleChallengeAutoJoin)
	mux.HandleFunc("POST /api/accounts/{vid}/act/auto-claim", s.handleActAutoClaim)
	mux.HandleFunc("GET /api/accounts/{vid}/reading", s.handleReadingConfig)
	mux.HandleFunc("POST /api/accounts/{vid}/reading", s.handleReadingConfig)
	mux.HandleFunc("POST /api/accounts/{vid}/reading/run", s.handleReadingRun)
	mux.HandleFunc("POST /api/accounts/{vid}/reading/stop", s.handleReadingStop)
	mux.HandleFunc("GET /api/logs", s.handleLogs)
	mux.HandleFunc("DELETE /api/logs", s.handleLogs)
	mux.HandleFunc("GET /api/settings/push", s.handlePushChannels)
	mux.HandleFunc("POST /api/settings/push", s.handlePushChannels)
	mux.HandleFunc("POST /api/settings/push/{type}/test", s.handlePushTest)
	mux.HandleFunc("GET /api/accounts/{vid}/token", s.handleAccountToken)
	mux.HandleFunc("POST /api/login", s.handleStartLogin)
	mux.HandleFunc("GET /api/login/{id}", s.handleLoginStatus)
	mux.HandleFunc("DELETE /api/login/{id}", s.handleCancelLogin)
	mux.HandleFunc("GET /api/login/{id}/qr.png", s.handleLoginQR)
	return noStore(http.NewCrossOriginProtection().Handler(s.auth(http.MaxBytesHandler(mux, 1<<20))))
}

func renderLoginHTML(errMsg string) string {
	return `<!doctype html><html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>登录 · PeraPera</title>
<link rel="icon" type="image/webp" href="/favicon.webp">
<link rel="preconnect" href="https://gw.alipayobjects.com" crossorigin>
<script>
  document.documentElement.dataset.theme =
    localStorage.getItem("perapera-theme") ||
    (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
</script>
<link rel="stylesheet" href="/font.css">
<style>
html.font-fallback{--font-sans:system-ui,sans-serif}
:root{color-scheme:light;--bg:#f6f4ef;--surface:#fffdf9;--text:#2a2620;--text-dim:#746e65;--border:#e6e1d5;--border-strong:#948a77;--accent:#b45309;--accent-strong:#8a3e06;--accent-soft:#f7ead7;--err:#b91c1c;--shadow:0 16px 45px rgba(76,59,36,.12);--font-sans:"TsangerJinKai02",system-ui,sans-serif}
html[data-theme="dark"]{color-scheme:dark;--bg:#171512;--surface:#201d19;--text:#eae5da;--text-dim:#a39c8f;--border:#383329;--border-strong:#736a5a;--accent:#e0a458;--accent-strong:#f0b869;--accent-soft:#332a1c;--err:#f87171;--shadow:0 16px 45px rgba(0,0,0,.35)}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;display:grid;place-items:center;padding:24px;background:var(--bg);color:var(--text);font:15px/1.5 var(--font-sans)}
.card{width:min(100%,390px);padding:40px;border:1px solid var(--border);border-radius:16px;background:var(--surface);box-shadow:var(--shadow)}
.brand{text-align:center;margin-bottom:28px}
.brand img{width:54px;height:54px;border-radius:14px}
.brand h1{font-size:22px;margin:14px 0 6px}
.brand p{color:var(--text-dim);margin:0;font-size:13px}
label{display:block;font-size:13px;font-weight:600;margin:16px 0 7px}
input{display:block;width:100%;padding:12px 13px;border:1px solid var(--border-strong);border-radius:9px;background:var(--surface);color:inherit;font:inherit}
input:focus-visible{outline:2px solid var(--accent);outline-offset:1px;border-color:var(--accent)}
.pw-wrap{position:relative}
.pw-wrap input{padding-right:66px}
.pw-toggle{position:absolute;top:50%;right:6px;transform:translateY(-50%);padding:7px 9px;border:0;border-radius:6px;background:transparent;color:var(--text-dim);font:inherit;font-size:12px;cursor:pointer}
.pw-toggle:hover{color:var(--accent);background:var(--accent-soft)}
.pw-toggle:focus-visible{outline:2px solid var(--accent);outline-offset:1px}
button[type=submit]{width:100%;margin-top:24px;padding:12px;border:0;border-radius:9px;background:var(--accent);color:#fff;font:600 15px inherit;cursor:pointer}
button[type=submit]:hover{background:var(--accent-strong)}
button[type=submit]:focus-visible{outline:2px solid var(--accent);outline-offset:2px}
.error{padding:10px 12px;border-radius:8px;background:color-mix(in srgb,var(--err) 12%,transparent);color:var(--err);font-size:13px;margin-bottom:12px}
</style>
<script>
  (function () {
    var sample = '400 15px "TsangerJinKai02"';
    var text = "欢迎回来";
    var done = function (ok) {
      if (ok || document.fonts.check(sample, text)) return;
      document.documentElement.classList.add("font-fallback");
    };
    var ready = document.fonts.load(sample, text).then(function () { return true; }, function () { return false; });
    var timed = new Promise(function (resolve) { setTimeout(function () { resolve(false); }, 700); });
    Promise.race([ready, timed]).then(done);
  })();
</script>
</head>
<body>
<main class="card">
  <div class="brand">
    <img src="/favicon.webp" alt="">
    <h1>欢迎回来</h1>
    <p>登录后管理你的阅读账号</p>
  </div>` + errMsg + `
  <form method="post">
    <label for="username">账号</label>
    <input id="username" name="username" autocomplete="username" placeholder="请输入登录账号" required>
    <label for="password">密码</label>
    <div class="pw-wrap">
      <input id="password" name="password" type="password" autocomplete="current-password" placeholder="请输入登录密码" required>
      <button type="button" id="pw-toggle" class="pw-toggle" aria-label="显示密码" aria-pressed="false">显示</button>
    </div>
    <button type="submit">登录</button>
  </form>
</main>
<script>
  const pw = document.getElementById("password");
  const pwToggle = document.getElementById("pw-toggle");
  pwToggle.addEventListener("click", () => {
    const show = pw.type === "password";
    pw.type = show ? "text" : "password";
    pwToggle.textContent = show ? "隐藏" : "显示";
    pwToggle.setAttribute("aria-pressed", String(show));
    pwToggle.setAttribute("aria-label", show ? "隐藏密码" : "显示密码");
  });
</script>
</body>
</html>`
}

func (s *Server) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	initStaticAssets()
	if r.URL.Query().Get("error") == "1" {
		serveAsset(w, r, loginErrAsset)
		return
	}
	serveAsset(w, r, loginPageAsset)
}

func (s *Server) handleAppPage(w http.ResponseWriter, r *http.Request) {
	initStaticAssets()
	serveAsset(w, r, appPageAsset)
}

func noStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("cache-control", "no-store")
		w.Header().Set("x-content-type-options", "nosniff")
		w.Header().Set("x-frame-options", "DENY")
		w.Header().Set("referrer-policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

// loadAccount loads an account or writes a 404/500 error response and returns nil.
func (s *Server) loadAccount(w http.ResponseWriter, vid string) *store.Credential {
	c, err := store.Load(s.db, vid)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return nil
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return nil
	}
	return c
}

// boolSetting reads a perapera_setting "1"/"0" toggle, returning defaultVal when unset.
func (s *Server) boolSetting(key string, defaultVal bool) bool {
	v, err := store.GetSetting(s.db, key)
	if err != nil {
		return defaultVal
	}
	return v == "1"
}

// handleBoolSetting handles POST {"enabled":bool} for per-account feature toggles.
func (s *Server) handleBoolSetting(w http.ResponseWriter, r *http.Request, keyPrefix, logSuffix string) {
	vid := r.PathValue("vid")
	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if s.loadAccount(w, vid) == nil {
		return
	}
	v, state := "0", "关闭"
	if body.Enabled {
		v, state = "1", "开启"
	}
	if err := store.SetSetting(s.db, keyPrefix+vid, v); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	s.logf("info", "reading", vid, logSuffix, state)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "enabled": body.Enabled})
}

// startPeriodic runs fn on a fixed interval (with optional initialDelay) until ctx or s.ctx cancels.
func (s *Server) startPeriodic(ctx context.Context, initialDelay, interval time.Duration, fn func(context.Context)) {
	runCtx, cancel := context.WithCancel(s.ctx)
	s.bgWG.Add(1)
	go func() {
		defer s.bgWG.Done()
		defer cancel()
		go func() {
			select {
			case <-ctx.Done():
				cancel()
			case <-runCtx.Done():
			}
		}()
		if initialDelay > 0 {
			timer := time.NewTimer(initialDelay)
			select {
			case <-runCtx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			fn(runCtx)
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				fn(runCtx)
			}
		}
	}()
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleReady(w http.ResponseWriter, r *http.Request) {
	if err := s.db.PingContext(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, errors.New("数据库不可用"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type accountView struct {
	Name             string `json:"name"`
	Avatar           string `json:"avatar"`
	UserVid          string `json:"user_vid"`
	ProfileUpdatedAt int64  `json:"profile_updated_at"`
	Remark           string `json:"remark"`
	Vid              string `json:"vid"`
	DeviceID         string `json:"device_id"`
	HasAccessToken   bool   `json:"has_access_token"`
	RotatedAt        int64  `json:"rotated_at"`
	CreatedAt        int64  `json:"created_at"`
}

func toView(c *store.Credential) accountView {
	return accountView{
		Name: c.Name, Avatar: c.Avatar, UserVid: c.UserVid, ProfileUpdatedAt: c.ProfileUpdatedAt,
		Remark: c.Remark, Vid: c.Vid, DeviceID: c.DeviceID, HasAccessToken: c.AccessToken != "",
		RotatedAt: c.RotatedAt.Unix(), CreatedAt: c.CreatedAt.Unix(),
	}
}

func (s *Server) handleListAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := store.List(s.db)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	views := make([]accountView, 0, len(list))
	for _, c := range list {
		views = append(views, toView(c))
	}
	writeJSON(w, http.StatusOK, views)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	vid := r.PathValue("vid")
	s.farmMu.Lock()
	defer s.farmMu.Unlock()
	if _, running := s.farms[vid]; running {
		writeErr(w, http.StatusConflict, errors.New("请先停止阅读，再删除账号"))
		return
	}
	err := store.Delete(s.db, vid)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	// Evict all in-memory per-account caches so re-adding this vid starts cleanly.
	s.client.ForgetAccount(vid)
	s.clearChallengeBackoff(vid)
	s.clearWeeklyBlocks(vid)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleUpdateRemark(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Remark string `json:"remark"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, errors.New("请求体不是 JSON"))
		return
	}
	if len([]rune(body.Remark)) > 100 {
		writeErr(w, http.StatusBadRequest, errors.New("备注过长(最多 100 字)"))
		return
	}
	err := store.UpdateRemark(s.db, r.PathValue("vid"), body.Remark)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRefreshAccount(w http.ResponseWriter, r *http.Request) {
	c := s.loadAccount(w, r.PathValue("vid"))
	if c == nil {
		return
	}
	next, err := s.client.Refresh(r.Context(), toUpstream(c))
	if err != nil {
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	c.AccessToken, c.RefreshToken, c.DeviceID, c.RotatedAt = next.AccessToken, next.RefreshToken, next.DeviceID, time.Now()
	writeJSON(w, http.StatusOK, toView(c))
}

func (s *Server) handleAccountToken(w http.ResponseWriter, r *http.Request) {
	c := s.loadAccount(w, r.PathValue("vid"))
	if c == nil {
		return
	}
	maxAge := 24 * time.Hour
	if v := r.URL.Query().Get("max_age"); v != "" {
		if parsed, err := time.ParseDuration(v); err == nil && parsed > 0 {
			maxAge = parsed
		}
	}
	if r.URL.Query().Get("force") == "1" || time.Since(c.RotatedAt) > maxAge {
		next, err := s.client.Refresh(r.Context(), toUpstream(c))
		if err != nil {
			writeErr(w, http.StatusBadGateway, err)
			return
		}
		c.AccessToken, c.RotatedAt = next.AccessToken, time.Now()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": c.AccessToken,
		"vid":          c.Vid,
		"rotated_at":   c.RotatedAt.Unix(),
	})
}

// ---- QR login sessions ----

func (s *Server) handleStartLogin(w http.ResponseWriter, r *http.Request) {
	id, err := s.logins.start()
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, errTooManyLogins) {
			status = http.StatusTooManyRequests
		}
		writeErr(w, status, err)
		return
	}
	if err := s.logins.waitQR(r.Context(), id, 8*time.Second); err != nil {
		// Free the background long-poll slot immediately if QR generation timed out or client aborted.
		s.logins.cancel(id)
		writeErr(w, http.StatusBadGateway, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"id":     id,
		"qr_url": "/api/login/" + id + "/qr.png",
	})
}

func (s *Server) handleLoginStatus(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.logins.get(r.PathValue("id"))
	if !ok {
		writeErr(w, http.StatusNotFound, errors.New("登录会话不存在或已过期"))
		return
	}
	resp := map[string]any{"status": sess.status}
	if sess.errMsg != "" {
		resp["error"] = sess.errMsg
	}
	if sess.status == "success" {
		resp["account"] = map[string]string{"vid": sess.creds.Vid}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCancelLogin(w http.ResponseWriter, r *http.Request) {
	s.logins.cancel(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLoginQR(w http.ResponseWriter, r *http.Request) {
	png, ok, err := s.logins.qrPNG(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("content-type", "image/png")
	_, _ = w.Write(png)
}

func toUpstream(c *store.Credential) *upstream.Credentials {
	return &upstream.Credentials{
		Vid: c.Vid, AccessToken: c.AccessToken, RefreshToken: c.RefreshToken, DeviceID: c.DeviceID,
	}
}
