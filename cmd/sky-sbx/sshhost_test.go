package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncludeSSH(t *testing.T) {
	dir := t.TempDir()
	user, conf := filepath.Join(dir, ".ssh", "config"), filepath.Join(dir, "a b", "ssh_config")
	want := `Include "` + filepath.ToSlash(conf) + `"` + "\n\n"
	for range 2 { // berkas belum ada, lalu sudah terpasang
		if err := includeSSH(user, conf); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(user); string(b) != want {
			t.Fatalf("config = %q", b)
		}
	}
	old := "Host lain\r\n  User saya\r\n"
	if err := os.WriteFile(user, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := includeSSH(user, conf); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(user); string(b) != want+old {
		t.Fatalf("setelan pengguna berubah: %q", b)
	}
}

func TestHostConfig(t *testing.T) {
	got := (&client{dir: "/home/a b/100%"}).hostConfig("/opt/x y/sky-sbx")
	for _, want := range []string{`ProxyCommand "/opt/x y/sky-sbx" proxy %r`, `IdentityFile "/home/a b/100%%/id_ed25519"`,
		`UserKnownHostsFile "/home/a b/100%%/known/%r"`, "StrictHostKeyChecking yes"} {
		if !strings.Contains(got, "  "+want+"\n") {
			t.Errorf("%s tidak ada di\n%s", want, got)
		}
	}
}
