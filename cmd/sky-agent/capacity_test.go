package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNominalMiB(t *testing.T) {
	for in, want := range map[int]int{11960: 12288, 12288: 12288, 11700: 11264, 64100: 64512, 3900: 4096} {
		if got := nominalMiB(in); got != want {
			t.Errorf("nominalMiB(%d) = %d, mau %d", in, got, want)
		}
	}
}

// Hanya blok yang benar-benar tertulis yang dihitung, bukan ukuran berkas sparse.
func TestScratchBytes(t *testing.T) {
	dir := t.TempDir()
	if n := scratchBytes(dir); n != 0 {
		t.Fatalf("tanpa VM: %d", n)
	}
	for _, id := range []string{"sr-a", "sr-b"} {
		root := filepath.Join(dir, "jailer", "firecracker", id, "root")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(filepath.Join(root, "scratch.ext4"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write(make([]byte, 1<<20)); err != nil {
			t.Fatal(err)
		}
		if err := f.Truncate(20 << 30); err != nil {
			t.Fatal(err)
		}
		if err := f.Sync(); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	if n := scratchBytes(dir); n < 2<<20 || n > 4<<20 {
		t.Fatalf("dua VM yang menulis 1 MiB: %d byte", n)
	}
}
