package main

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"testing/quick"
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
