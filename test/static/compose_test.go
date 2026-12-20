// Package static berisi pemeriksaan statis atas file deploy (tanpa Docker).
package static

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

// Aturan keras security-model §4.2: tidak ada mount docker.sock, tidak ada privileged.
func TestComposeHasNoDockerSocketOrPrivileged(t *testing.T) {
	f, err := os.Open("../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i] // komentar boleh menyebut docker.sock
		}
		if strings.Contains(line, "docker.sock") {
			t.Errorf("baris %d me-mount docker.sock: %q", n, sc.Text())
		}
		if strings.Contains(strings.ReplaceAll(line, " ", ""), "privileged:true") {
			t.Errorf("baris %d memakai privileged: %q", n, sc.Text())
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
}
