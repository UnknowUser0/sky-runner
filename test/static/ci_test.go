package static

import (
	"os"
	"strings"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v3"
)

// Pagar biaya CI: setiap workflow wajib punya concurrency dengan
// cancel-in-progress, setiap job wajib timeout-minutes (maks 30 menit; 120
// untuk workflow yang hanya dipicu tag rilis), dan tidak boleh memakai runner
// sky-runner/self-hosted (CI tidak boleh bergantung pada infrastruktur yang
// sedang diuji).
func TestWorkflowsAreCheap(t *testing.T) {
	files, _ := filepath.Glob("../../.github/workflows/*.yml")
	if len(files) == 0 {
		t.Fatal("tidak ada workflow")
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var wf struct {
			On map[string]struct {
				Tags     []string `yaml:"tags"`
				Branches []string `yaml:"branches"`
			} `yaml:"on"`
			Concurrency struct {
				Group            string `yaml:"group"`
				CancelInProgress bool   `yaml:"cancel-in-progress"`
			} `yaml:"concurrency"`
			Jobs map[string]struct {
				RunsOn  any `yaml:"runs-on"`
				Timeout int    `yaml:"timeout-minutes"`
				If      string `yaml:"if"`
			} `yaml:"jobs"`
		}
		if err := yaml.Unmarshal(raw, &wf); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if wf.Concurrency.Group == "" || !wf.Concurrency.CancelInProgress {
			t.Errorf("%s: concurrency + cancel-in-progress wajib", f)
		}
		for name, j := range wf.Jobs {
			limit := 30
			if strings.Contains(j.If, "refs/tags/") {
				limit = 120 // job rilis (hanya tag): jarang jalan, boleh lama (kompilasi kernel)
			}
			if j.Timeout <= 0 || j.Timeout > limit {
				t.Errorf("%s job %s: timeout-minutes wajib 1..%d, sekarang %d", f, name, limit, j.Timeout)
			}
			r, ok := j.RunsOn.(string)
			if !ok || r == "self-hosted" {
				t.Errorf("%s job %s: runs-on harus satu label (bukan self-hosted), sekarang %v", f, name, j.RunsOn)
			}
			// Rilis tidak boleh bergantung pada infrastruktur yang sedang diuji.
			if strings.Contains(j.If, "refs/tags/") && !strings.HasPrefix(r, "ubuntu-") {
				t.Errorf("%s job %s: job rilis harus di runner GitHub-hosted, sekarang %v", f, name, j.RunsOn)
			}
		}
	}
}
