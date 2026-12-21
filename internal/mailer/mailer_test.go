package mailer

import (
	"net/mail"
	"strings"
	"testing"
)

func TestBuildNoHeaderInjection(t *testing.T) {
	from, _ := mail.ParseAddress("sky <a@b.co>")
	to, _ := mail.ParseAddress("u@x.co")
	out := string(build(from, to, "Halo\r\nBcc: evil@x.co", "teks é", "<b>html</b>"))
	if strings.Contains(out, "\r\nBcc:") {
		t.Fatalf("header disisipkan:\n%s", out)
	}
	if !strings.Contains(out, "multipart/alternative") || !strings.Contains(out, "=C3=A9") {
		t.Fatalf("format salah:\n%s", out)
	}
	if (Config{Host: "h"}).Enabled() || !(Config{Host: "h", From: "a@b.co"}).Enabled() {
		t.Fatal("Enabled salah")
	}
	if err := (Config{Host: "h", From: "a@b.co"}).Send(t.Context(), "x\r\nBcc: y@z.co", "s", "t", "h"); err == nil {
		t.Fatal("tujuan dengan CRLF harus ditolak")
	}
}
