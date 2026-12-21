package secretbox

import "testing"

func TestSealOpen(t *testing.T) {
	b, err := New("0123456789abcdef-master")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := b.Seal([]byte("rahasia"), "github.key")
	if got, err := b.Open(s, "github.key"); err != nil || string(got) != "rahasia" {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := b.Open(s, "github.webhook"); err == nil {
		t.Fatal("aad berbeda harus gagal")
	}
	s[len(s)-1] ^= 1
	if _, err := b.Open(s, "github.key"); err == nil {
		t.Fatal("data diubah harus gagal")
	}
	if _, err := New("pendek"); err == nil {
		t.Fatal("master key pendek harus ditolak")
	}
}
