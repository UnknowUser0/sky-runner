package main

import (
	"slices"
	"strings"
	"testing"
)

func TestUpgradeCmd(t *testing.T) {
	if a := upgradeCmd("https://cp.example"); a[len(a)-1] != "https://cp.example" {
		t.Fatalf("https tidak boleh menambah opsi: %q", a)
	}
	if a := upgradeCmd("http://localhost:8080"); !slices.Contains(a, "--allow-http") {
		t.Fatalf("http perlu --allow-http: %q", a)
	}
}

// Perintah baru yang lupa ditambahkan ke autocomplete ketahuan di sini.
func TestCompletionCoversUsage(t *testing.T) {
	_, rest, _ := strings.Cut(completion, `words="`)
	list, _, _ := strings.Cut(rest, `"`)
	have := strings.Fields(list)
	for _, l := range strings.Split(usage, "\n") {
		l, ok := strings.CutPrefix(l, "  sky-agent ")
		if !ok {
			continue
		}
		names, _, _ := strings.Cut(l, "  ")
		for _, n := range strings.Split(names, "|") {
			if n = strings.Fields(n)[0]; !slices.Contains(have, n) {
				t.Errorf("%q belum ada di completion.bash", n)
			}
		}
	}
}
