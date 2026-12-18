// The server starts the local web service for account management and reading
// challenge scheduling. Configuration is injected via environment variables.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/web"
)

func main() {
	if handled, code := parseCLI(os.Args[1:], os.Stdout, os.Stderr); handled {
		os.Exit(code)
	}
	loadDotEnv(".env")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dbPath := envOr("PERAPERA_DB", "data/perapera.db")
	host := envOr("PERAPERA_HOST", "127.0.0.1")
	port := envOr("PERAPERA_PORT", "8080")
	authEnabled := os.Getenv("PERAPERA_USERNAME") != ""
	if authEnabled != (os.Getenv("PERAPERA_PASSWORD") != "") {
		fatalf("PERAPERA_USERNAME 和 PERAPERA_PASSWORD 必须同时设置或同时留空")
	}
	addr := net.JoinHostPort(host, port)
	db, err := store.Open(dbPath)
	if err != nil {
		fatalf("打开数据库失败: %v", err)
	}
	defer db.Close()
	app := web.New(db)
	defer app.Close()
	app.StartFarmScheduler(ctx)
	app.StartWeeklyClaimScheduler(ctx)
	app.StartChallengeAutoJoinScheduler(ctx)
	app.StartSendInfiniteScheduler(ctx)
	app.ResumeInterrupted()
	store.AddLog(db, "info", "serve", "", "Web 服务已启动,监听 "+addr)
	if !authEnabled && !isLoopback(host) {
		msg := "未设置 PERAPERA_USERNAME/PERAPERA_PASSWORD,且监听地址 " + host + " 不是本机回环,能访问该端口的任何人都可管理账号并读取凭据"
		store.AddLog(db, "warn", "serve", "", msg)
		fmt.Fprintln(os.Stderr, "警告: "+msg)
	}
	srv := &http.Server{
		Addr:              addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// Bound request reads too: the 1 MiB body cap limits size but not time, so a client
		// trickling a body could otherwise hold a connection open indefinitely.
		ReadTimeout: 30 * time.Second,
		IdleTimeout: 60 * time.Second,
	}
	shutdownDone := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		close(shutdownDone)
	}()
	fmt.Printf("PeraPera Web UI: http://%s\n", addr)
	listenErr := srv.ListenAndServe()
	if listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
		fmt.Fprintf(os.Stderr, "Web 服务失败: %v\n", listenErr)
		app.Close()
		db.Close()
		os.Exit(1)
	}
	<-shutdownDone
}

// parseCLI handles command-line flags. It returns handled=true when the process
// should exit with code instead of starting the web server.
func parseCLI(args []string, stdout, stderr io.Writer) (handled bool, code int) {
	fs := flag.NewFlagSet("perapera", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	var showVersion bool
	fs.BoolVar(&showVersion, "version", false, "显示版本信息并退出")
	fs.BoolVar(&showVersion, "v", false, "显示版本信息并退出")

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printUsage(stdout)
			return true, 0
		}
		fmt.Fprintf(stderr, "参数错误: %v\n使用 --help 查看帮助。\n", err)
		return true, 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "不支持的参数: %s\n使用 --help 查看帮助。\n", strings.Join(fs.Args(), " "))
		return true, 2
	}
	if showVersion {
		fmt.Fprintln(stdout, versionString())
		return true, 0
	}
	return false, 0
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `PeraPera - 自托管自动化阅读控制台

用法:
  perapera [选项]

选项:
  -h, --help       显示帮助信息并退出
  -v, --version    显示版本信息并退出

环境变量（也可写入当前目录的 .env 文件，不覆盖已有环境变量）:
  PERAPERA_HOST           监听地址（默认 127.0.0.1）
  PERAPERA_PORT           Web 控制台端口（默认 8080）
  PERAPERA_DB             SQLite 数据库路径（默认 data/perapera.db）
  PERAPERA_USERNAME       Web 登录账号（需与 PERAPERA_PASSWORD 同时设置）
  PERAPERA_PASSWORD       Web 登录密码
  PERAPERA_ALLOWED_HOSTS  未设密码时额外接受的 DNS Host 名称（逗号分隔）
  TZ                      每日阅读任务使用的时区（默认系统时区）
`)
}

func versionString() string {
	rev, dirty := buildVCSInfo()
	return formatVersion(web.Version, runtime.Version(), runtime.GOOS, runtime.GOARCH, rev, dirty)
}

func buildVCSInfo() (rev string, dirty bool) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "", false
	}
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	return rev, dirty
}

func formatVersion(version, goVersion, goos, goarch, rev string, dirty bool) string {
	meta := make([]string, 0, 2)
	if rev != "" {
		short := rev
		if len(short) > 7 {
			short = short[:7]
		}
		if dirty {
			short += "-dirty"
		}
		meta = append(meta, short)
	}
	meta = append(meta, goVersion+" "+goos+"/"+goarch)
	return fmt.Sprintf("perapera v%s (%s)", strings.TrimPrefix(version, "v"), strings.Join(meta, ", "))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// loadDotEnv reads simple KEY=VALUE entries without overriding existing environment variables.
func loadDotEnv(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		// Strip only a matching outer pair of quotes so passwords containing quotes stay intact.
		if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
			v = v[1 : len(v)-1]
		}
		if k != "" {
			if _, exists := os.LookupEnv(k); !exists {
				_ = os.Setenv(k, v)
			}
		}
	}
}
