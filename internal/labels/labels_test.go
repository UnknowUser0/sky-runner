package labels

import (
	"os"
	"strings"
	"testing"
)

func TestRepoLabelsFileIsValid(t *testing.T) {
	s, err := Load("../../config/labels.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Names(), ","); got != "sky-runner-large,sky-runner-medium,sky-runner-small" {
		t.Fatalf("names = %s", got)
	}
}

func TestParseRejects(t *testing.T) {
	for name, body := range map[string]string{
		"kosong":           "labels: {}",
		"prefix salah":     "labels: {gpu: {vcpu: 2, memory_mib: 4096, disk_gib: 20}}",
		"vcpu nol":         "labels: {sky-runner-x: {vcpu: 0, memory_mib: 4096, disk_gib: 20}}",
		"field typo":       "labels: {sky-runner-x: {vcpu: 2, memory_gib: 4, disk_gib: 20}}",
		"yaml rusak":       "labels: [",
		"image salah":      "labels: {sky-runner-x: {vcpu: 2, memory_mib: 4096, disk_gib: 20, image: windows}}",
		"memori kekecilan": "labels: {sky-runner-x: {vcpu: 2, memory_mib: 128, disk_gib: 20}}",
	} {
		if _, err := Parse([]byte(body)); err == nil {
			t.Errorf("%s: seharusnya error", name)
		}
	}
}

func TestMatch(t *testing.T) {
	b, _ := os.ReadFile("../../config/labels.yaml")
	s, err := Parse(append(b, "\n  sky-runner-arm: { vcpu: 2, memory_mib: 4096, disk_gib: 20, image: linux-arm64 }\n"...))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		labels     []string
		ours       bool
		label      string
		vcpu       int
		rejectPart string
	}{
		{[]string{"ubuntu-latest"}, false, "", 0, ""},
		{[]string{"sky-runner-medium"}, true, "sky-runner-medium", 4, ""},
		{[]string{"self-hosted", "Linux", "X64", "Sky-Runner-Small"}, true, "sky-runner-small", 2, ""},
		{[]string{"sky-runner-xl"}, true, "sky-runner-xl", 0, "tidak dikenal"},
		{[]string{"sky-runner-small", "gpu"}, true, "sky-runner-small", 0, "tidak didukung"},
		{[]string{"sky-runner-small", "sky-runner-large"}, true, "sky-runner-small", 0, "lebih dari satu"},
		{[]string{"self-hosted", "ARM64", "sky-runner-arm"}, true, "sky-runner-arm", 2, ""},
		{[]string{"x64", "sky-runner-arm"}, true, "sky-runner-arm", 2, "image arm64, bukan x64"},
		{[]string{"arm64", "sky-runner-small"}, true, "sky-runner-small", 2, "image x64, bukan arm64"},
	}
	for _, tc := range cases {
		d := s.Match(tc.labels)
		if d.Ours != tc.ours || d.Label != tc.label || d.Size.VCPU != tc.vcpu || !strings.Contains(d.Reject, tc.rejectPart) || (tc.rejectPart == "" && d.Reject != "") {
			t.Errorf("Match(%v) = %+v", tc.labels, d)
		}
	}
}

// Label nonaktif tetap dikenali (Off=true) supaya store bisa melayani tenant milik admin.
func TestMatchOff(t *testing.T) {
	s, err := Load("../../config/labels.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s = s.WithOff(map[string]bool{"sky-runner-small": true})
	d := s.Match([]string{"sky-runner-small"})
	if !d.Ours || !d.Off || d.Reject != "" || d.Size.VCPU != 2 {
		t.Fatalf("small nonaktif: %+v", d)
	}
	if d := s.Match([]string{"sky-runner-medium"}); d.Off || d.Reject != "" {
		t.Fatalf("medium aktif: %+v", d)
	}
	if got := strings.Join(s.Names(), ","); got != "sky-runner-large,sky-runner-medium" {
		t.Fatalf("names = %s", got)
	}
}
