package vm

import (
	"bytes"
	"strings"
	"testing"
)

func TestCappedWriter(t *testing.T) {
	var buf bytes.Buffer
	c := newCappedWriter(&buf, 10)
	for _, s := range []string{"12345", "6789012345", "lagi"} {
		if n, err := c.Write([]byte(s)); err != nil || n != len(s) {
			t.Fatalf("write %q = %d, %v", s, n, err)
		}
	}
	got := buf.String()
	if !strings.HasPrefix(got, "1234567890\n[sky-agent") || strings.Count(got, "dipotong") != 1 || strings.Contains(got, "lagi") {
		t.Fatalf("log = %q", got)
	}
}
