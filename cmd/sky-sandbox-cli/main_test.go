package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseForward(t *testing.T) {
	for in, want := range map[string][2]int{"3000": {3000, 3000}, "8080:80": {8080, 80}, "1:65535": {1, 65535}} {
		if l, r, err := parseForward(in); err != nil || l != want[0] || r != want[1] {
			t.Errorf("%s: %d %d %v", in, l, r, err)
		}
	}
	for _, in := range []string{"", "0", "70000", "a", "80:", ":80", "1:2:3", "-1", "80:0"} {
		if _, _, err := parseForward(in); err == nil {
			t.Errorf("%q diterima", in)
		}
	}
}

func TestSSHConfig(t *testing.T) {
	l := strings.Split(sshConfig("/opt/a b/100%/cli", "/home/a b/id%", "/tmp/k n", "sb-x"), "\n")
	for _, want := range []string{
		"User runner", `ProxyCommand "/opt/a b/100%%/cli" proxy sb-x`, `IdentityFile "/home/a b/id%%"`, `UserKnownHostsFile "/tmp/k n"`,
		"HostKeyAlias sb-x", "StrictHostKeyChecking yes", "IdentitiesOnly yes", "ExitOnForwardFailure yes",
	} {
		if !slices.Contains(l, want) {
			t.Errorf("%s tidak ada di %q", want, l)
		}
	}
}

func TestConsoleURL(t *testing.T) {
	for in, want := range map[string]string{
		"runner.contoh.com":                            "https://runner.contoh.com",
		"https://runner.contoh.com/dashboard#/account": "https://runner.contoh.com",
		"http://localhost:8080/":                       "http://localhost:8080",
	} {
		if got, err := consoleURL(in); err != nil || got != want {
			t.Errorf("%s: %s %v", in, got, err)
		}
	}
	for _, in := range []string{"", "ftp://x", "https://"} {
		if got, err := consoleURL(in); err == nil {
			t.Errorf("%q diterima: %s", in, got)
		}
	}
}

func TestForwardReconnects(t *testing.T) {
	n := 0
	err := keep(context.Background(), time.Millisecond, func() error {
		if n++; n < 3 {
			return errors.New("putus")
		}
		return errNoSandbox
	})
	if n != 3 || !errors.Is(err, errNoSandbox) {
		t.Fatalf("n=%d err=%v", n, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	n = 0
	if err := keep(ctx, time.Hour, func() error { n++; cancel(); return errors.New("putus") }); err != nil || n != 1 {
		t.Fatalf("setelah dihentikan: n=%d err=%v", n, err)
	}
	if err := keep(context.Background(), time.Hour, func() error { return &apiError{401, "x"} }); err == nil {
		t.Fatal("izin yang dicabut dicoba terus")
	}
}
