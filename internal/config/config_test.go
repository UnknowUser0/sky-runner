package config

import (
	"fmt"
	"strings"
	"testing"
)

func TestSecretNeverPrinted(t *testing.T) {
	s := Secret{"hunter2"}
	for _, got := range []string{fmt.Sprint(s), fmt.Sprintf("%v %+v %#v %s", s, s, s, s)} {
		if got == "" || strings.Contains(got, "hunter2") {
			t.Fatalf("secret bocor: %q", got)
		}
	}
}

func TestDatabasePasswordAndMasterKey(t *testing.T) {
	t.Setenv("SKY_MASTER_KEY", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	if _, err := LoadController(); err == nil {
		t.Fatal("tanpa POSTGRES_PASSWORD harus gagal")
	}
	t.Setenv("POSTGRES_PASSWORD", "pw")
	c, err := LoadController()
	if err != nil || c.MasterKey.Reveal() != "pw" {
		t.Fatalf("master key default harus = password db: %v", err)
	}
	t.Setenv("SKY_MASTER_KEY", "kunci-sendiri")
	if c, _ = LoadController(); c.MasterKey.Reveal() != "kunci-sendiri" {
		t.Fatal("SKY_MASTER_KEY harus menimpa")
	}
}

func TestPublicURL(t *testing.T) {
	t.Setenv("POSTGRES_PASSWORD", "x")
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
