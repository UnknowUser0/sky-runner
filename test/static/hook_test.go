package static

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Menjalankan hook job-started dengan payload event tiruan (butuh sh dan jq).
func TestJobStartedHookForkPolicy(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq tidak ada")
	}
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	same := write("same.json", `{"pull_request":{"head":{"repo":{"full_name":"acme/app"}}},"repository":{"full_name":"acme/app"}}`)
	fork := write("fork.json", `{"pull_request":{"head":{"repo":{"full_name":"evil/app"}}},"repository":{"full_name":"acme/app"}}`)
	deleted := write("deleted.json", `{"pull_request":{"head":{"repo":null}},"repository":{"full_name":"acme/app"}}`)

	cases := []struct {
		name, event, path, allow string
		wantOK                   bool
	}{
		{"push selalu boleh", "push", "", "0", true},
		{"PR dari repo sendiri", "pull_request", same, "0", true},
		{"PR dari fork ditolak", "pull_request", fork, "0", false},
		{"pull_request_target dari fork ditolak", "pull_request_target", fork, "0", false},
		{"fork yang repo-nya dihapus ditolak", "pull_request", deleted, "0", false},
		{"PR tanpa payload ditolak", "pull_request", "/tidak/ada", "0", false},
		{"fork diizinkan tenant", "pull_request", fork, "1", true},
	}
	for _, tc := range cases {
		cmd := exec.Command("sh", "../../image/job-started.sh")
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "GITHUB_EVENT_NAME=" + tc.event, "GITHUB_EVENT_PATH=" + tc.path, "SKY_ALLOW_FORK=" + tc.allow}
		err := cmd.Run()
		if (err == nil) != tc.wantOK {
			t.Errorf("%s: err=%v, wantOK=%v", tc.name, err, tc.wantOK)
		}
	}
}
