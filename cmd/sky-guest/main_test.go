//go:build linux

package main

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestWithWorkDir(t *testing.T) {
	enc := base64.StdEncoding.EncodeToString
	in := enc([]byte(`{".runner":"` + enc([]byte(`{"AgentId":12345678901234567890,"WorkFolder":"_work"}`)) + `",".credentials":"cmFoYXNpYQ=="}`))
	out, err := withWorkDir(in, "/kerja")
	if err != nil {
		t.Fatal(err)
	}
	var files map[string][]byte // []byte di JSON = base64
	b, _ := base64.StdEncoding.DecodeString(out)
	if err := json.Unmarshal(b, &files); err != nil {
		t.Fatal(err)
	}
	if got, want := string(files[".runner"]), `{"AgentId":12345678901234567890,"WorkFolder":"/kerja"}`; got != want {
		t.Errorf(".runner = %s, mau %s", got, want)
	}
	if string(files[".credentials"]) != "rahasia" {
		t.Error("file lain ikut berubah")
	}
	for _, bad := range []string{"", "bukan base64!", enc([]byte(`{}`))} {
		if _, err := withWorkDir(bad, "/kerja"); err == nil {
			t.Errorf("%q harus ditolak", bad)
		}
	}
}
