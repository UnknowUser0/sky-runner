package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadSecretFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string, mode os.FileMode) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(p, mode); err != nil { // abaikan umask
			t.Fatal(err)
		}
		return p
	}

	cases := []struct {
		name    string
		path    string
		want    string
		wantErr bool
	}{
		{"0400 ok, spasi dipangkas", write("a", "  s3cret\n", 0o400), "s3cret", false},
		{"0440 ok", write("b", "x", 0o440), "x", false},
		{"world-readable ditolak", write("c", "x", 0o444), "", true},
		{"kosong ditolak", write("d", " \n", 0o400), "", true},
		{"tidak ada", filepath.Join(dir, "nope"), "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := ReadSecretFile(tc.path)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if s.Reveal() != tc.want {
				t.Fatalf("got %q want %q", s.Reveal(), tc.want)
			}
		})
	}
}

func TestSecretNeverPrinted(t *testing.T) {
	s := Secret{"hunter2"}
	for _, got := range []string{fmt.Sprint(s), fmt.Sprintf("%v %+v %#v %s", s, s, s, s)} {
		if got == "" || strings.Contains(got, "hunter2") {
			t.Fatalf("secret bocor: %q", got)
		}
	}
}

func TestDashboardPasswordOptional(t *testing.T) {
	dir := t.TempDir()
	put := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Setenv("GITHUB_APP_ID", "1")
	t.Setenv("SKY_DB_PASSWORD_FILE", put("db", "x"))
	t.Setenv("SKY_WEBHOOK_SECRET_FILE", put("wh", "x"))
	t.Setenv("SKY_APP_PRIVATE_KEY_FILE", put("key", "x"))
	for _, tc := range []struct{ name, path, want string }{
		{"tidak ada", filepath.Join(dir, "nope"), ""},
		{"kosong", put("empty", ""), ""},
		{"terisi", put("dash", "pw\n"), "pw"},
	} {
		t.Setenv("SKY_DASHBOARD_PASSWORD_FILE", tc.path)
		c, err := LoadController()
		if err != nil || c.DashboardPassword.Reveal() != tc.want {
			t.Fatalf("%s: password %q, err %v", tc.name, c.DashboardPassword.Reveal(), err)
		}
	}
}

func TestPublicURL(t *testing.T) {
	dir := t.TempDir()
	put := func(name string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o400); err != nil {
			t.Fatal(err)
		}
		return p
	}
	t.Setenv("GITHUB_APP_ID", "1")
	t.Setenv("SKY_DB_PASSWORD_FILE", put("db"))
	t.Setenv("SKY_WEBHOOK_SECRET_FILE", put("wh"))
	t.Setenv("SKY_APP_PRIVATE_KEY_FILE", put("key"))
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"https://runner.contoh.com/", "https://runner.contoh.com", true},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080", true},
		{"runner.contoh.com", "", false},
		{"https://runner.contoh.com/sub", "", false},
		{"ftp://x", "", false},
	} {
		t.Setenv("SKY_PUBLIC_URL", tc.in)
		c, err := LoadController()
		if (err == nil) != tc.ok || (err == nil && c.PublicURL != tc.want) {
			t.Errorf("%q: PublicURL %q, err %v", tc.in, c.PublicURL, err)
		}
	}
}
