// The server starts the local web service for account management and reading
// challenge scheduling. Configuration is injected via environment variables.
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
