package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/quick"

	"github.com/27Aaron/PeraPera/internal/web"
)

// C1: isLoopback classifies loopback vs non-loopback hosts accurately and JoinHostPort round-trips IPv4/IPv6.
func TestProperty_C1_LoopbackAndHostPort(t *testing.T) {
	for _, h := range []string{"localhost", "127.0.0.1", "127.0.0.2", "::1"} {
		if !isLoopback(h) {
			t.Errorf("isLoopback(%q) = false, want true", h)
		}
	}
	for _, h := range []string{"", "0.0.0.0", "::", "192.168.1.1", "example.com"} {
		if isLoopback(h) {
			t.Errorf("isLoopback(%q) = true, want false", h)
		}
	}
	hosts := []string{"127.0.0.1", "0.0.0.0", "::1", "::", "localhost"}
	f := func(hi uint8, port uint16) bool {
		h := hosts[int(hi)%len(hosts)]
		p := strconv.Itoa(int(port))
		gh, gp, err := net.SplitHostPort(net.JoinHostPort(h, p))
		return err == nil && gh == h && gp == p
	}
	if err := quick.Check(f, &quick.Config{MaxCount: 100}); err != nil {
		t.Fatal(err)
	}
}

// Counterexample fix: loadDotEnv strips only a matching outer quote pair, preserving interior quotes in passwords.
func TestProperty_LoadDotEnvPreservesInteriorQuotes(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), ".env")
	content := "TEST_PP_A='abc\"'\nTEST_PP_B=\"'xyz\"\nTEST_PP_C=\"plain\"\nTEST_PP_D=raw\"quote\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"TEST_PP_A", "TEST_PP_B", "TEST_PP_C", "TEST_PP_D"} {
		t.Cleanup(func() { os.Unsetenv(k) })
	}
	loadDotEnv(envFile)
	wants := map[string]string{
		"TEST_PP_A": `abc"`,
		"TEST_PP_B": `'xyz`,
		"TEST_PP_C": `plain`,
		"TEST_PP_D": `raw"quote`,
	}
	for k, want := range wants {
		if got := os.Getenv(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestParseCLI(t *testing.T) {
	t.Run("no args starts server", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		handled, code := parseCLI(nil, &out, &errBuf)
		if handled || code != 0 || out.Len() != 0 || errBuf.Len() != 0 {
			t.Fatalf("got handled=%v code=%d out=%q err=%q", handled, code, out.String(), errBuf.String())
		}
	})

	for _, flagArg := range []string{"-h", "-help", "--help"} {
		t.Run("help "+flagArg, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			handled, code := parseCLI([]string{flagArg}, &out, &errBuf)
			if !handled || code != 0 || errBuf.Len() != 0 {
				t.Fatalf("got handled=%v code=%d err=%q", handled, code, errBuf.String())
			}
			for _, want := range []string{"用法:", "--help", "--version", "PERAPERA_HOST", "PERAPERA_PORT", "PERAPERA_DB", "PERAPERA_USERNAME", "PERAPERA_PASSWORD", "PERAPERA_ALLOWED_HOSTS"} {
				if !strings.Contains(out.String(), want) {
					t.Errorf("help output missing %q:\n%s", want, out.String())
				}
			}
		})
	}

	for _, flagArg := range []string{"-v", "-version", "--version"} {
		t.Run("version "+flagArg, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			handled, code := parseCLI([]string{flagArg}, &out, &errBuf)
			if !handled || code != 0 || errBuf.Len() != 0 {
				t.Fatalf("got handled=%v code=%d err=%q", handled, code, errBuf.String())
			}
			wantPrefix := "perapera v" + web.Version + " ("
			if !strings.HasPrefix(out.String(), wantPrefix) {
				t.Errorf("version output = %q, want prefix %q", out.String(), wantPrefix)
			}
		})
	}

	t.Run("version false starts server", func(t *testing.T) {
		var out, errBuf bytes.Buffer
		handled, code := parseCLI([]string{"-v=false"}, &out, &errBuf)
		if handled || code != 0 || out.Len() != 0 || errBuf.Len() != 0 {
			t.Fatalf("got handled=%v code=%d out=%q err=%q", handled, code, out.String(), errBuf.String())
		}
	})

	for _, args := range [][]string{{"--unknown"}, {"-x"}, {"serve"}, {"--", "extra"}, {"-v", "extra"}} {
		t.Run("invalid "+strings.Join(args, " "), func(t *testing.T) {
			var out, errBuf bytes.Buffer
			handled, code := parseCLI(args, &out, &errBuf)
			if !handled || code != 2 || out.Len() != 0 {
				t.Fatalf("got handled=%v code=%d out=%q err=%q", handled, code, out.String(), errBuf.String())
			}
			if !strings.Contains(errBuf.String(), "--help") {
				t.Errorf("stderr %q does not hint --help", errBuf.String())
			}
		})
	}
}

func TestFormatVersion(t *testing.T) {
	cases := []struct {
		version, goVer, goos, goarch, rev string
		dirty                             bool
		want                              string
	}{
		{"0.6.0", "go1.27.3", "linux", "amd64", "", false, "perapera v0.6.0 (go1.27.3 linux/amd64)"},
		{"v0.6.0", "go1.27.3", "darwin", "arm64", "5663d0f123456789", false, "perapera v0.6.0 (5663d0f, go1.27.3 darwin/arm64)"},
		{"0.6.0", "go1.27.3", "darwin", "arm64", "5663d0f123456789", true, "perapera v0.6.0 (5663d0f-dirty, go1.27.3 darwin/arm64)"},
		{"0.6.0", "go1.27.3", "windows", "amd64", "abc", false, "perapera v0.6.0 (abc, go1.27.3 windows/amd64)"},
	}
	for _, c := range cases {
		if got := formatVersion(c.version, c.goVer, c.goos, c.goarch, c.rev, c.dirty); got != c.want {
			t.Errorf("formatVersion(%q, %q, %q, %q, %q, %v) = %q, want %q",
				c.version, c.goVer, c.goos, c.goarch, c.rev, c.dirty, got, c.want)
		}
	}
}
