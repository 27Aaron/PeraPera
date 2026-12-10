// The server starts the local web service for account management and reading
// challenge scheduling. All operations go through the browser UI, and
// configuration is injected via environment variables.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/27Aaron/PeraPera/internal/store"
	"github.com/27Aaron/PeraPera/internal/web"
)

func main() {
	loadDotEnv(".env")
	// Capture SIGTERM too: it is the default kill signal for systemd and bare
	// processes, and skipping it would bypass graceful shutdown.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dbPath := os.Getenv("PERAPERA_DB")
	if dbPath == "" {
		dbPath = "data/perapera.db"
	}
	host := os.Getenv("PERAPERA_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	port := os.Getenv("PERAPERA_PORT")
	if port == "" {
		port = "8080"
	}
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
	srv := &http.Server{Addr: addr, Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second}
	// ListenAndServe returns as soon as Shutdown starts, so wait for draining to
	// actually finish before wrapping up; otherwise in-flight requests hit a closed DB.
	shutdownDone := make(chan struct{})
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		close(shutdownDone)
	}()
	fmt.Printf("PeraPera Web UI: http://%s\n", addr)
	listenErr := srv.ListenAndServe()
	serverFailed := listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed)
	if serverFailed {
		fmt.Fprintf(os.Stderr, "Web 服务失败: %v\n", listenErr)
	} else {
		<-shutdownDone
	}
	if serverFailed {
		// os.Exit skips defers: close resources explicitly, then exit non-zero so
		// systemd/docker can detect the failure.
		app.Close()
		db.Close()
		os.Exit(1)
	}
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

// loadDotEnv reads simple KEY=VALUE entries and does not override existing
// environment variables.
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
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), "\"'")
		if k != "" {
			if _, exists := os.LookupEnv(k); !exists {
				_ = os.Setenv(k, v)
			}
		}
	}
}
