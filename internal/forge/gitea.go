package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/store"
	"github.com/UnknowUser0/sky-runner/internal/webhook"
)

type gitea struct{}

func (gitea) api(ctx context.Context, c *conn, method, path string, in, out any) error {
	return c.call(ctx, "token "+c.token, method, "/api/v1"+path, in, out)
}

func (g gitea) verify(ctx context.Context, c *conn) (string, string, error) {
	var a struct {
		Name  string `json:"name"`
		Login string `json:"login"`
	}
	err := g.api(ctx, c, http.MethodGet, "/orgs/"+url.PathEscape(c.owner), nil, &a)
	if err == nil && a.Name != "" {
		return a.Name, "Organization", nil
	}
	if isStatus(err, http.StatusNotFound) {
		err = g.api(ctx, c, http.MethodGet, "/users/"+url.PathEscape(c.owner), nil, &a)
		if err == nil && a.Login != "" {
			return a.Login, "User", nil
		}
	}
	switch {
	case isStatus(err, http.StatusNotFound):
		return "", "", errors.New("pemilik tidak ditemukan di server itu")
	case isStatus(err, http.StatusUnauthorized, http.StatusForbidden):
		return "", "", errors.New("Gitea menolak token. Izin yang dibutuhkan: repository (read and write), organization (read), dan user (read)")
	case err == nil:
		return "", "", errors.New("server itu tidak menjawab seperti Gitea")
	}
	return "", "", err
}

func (gitea) signed(secret string, r *http.Request, body []byte) bool {
	return webhook.VerifySignature([]byte(secret), body, "sha256="+r.Header.Get("X-Gitea-Signature"))
}

func (g gitea) event(ctx context.Context, m *Manager, c *conn, r *http.Request, body []byte) (*store.JobEvent, labels.Decision, error) {
	if r.Header.Get("X-Gitea-Event") != "workflow_job" {
		return nil, labels.Decision{}, nil
	}
	var p struct {
		Action string `json:"action"`
		Job    struct {
			ID         int64    `json:"id"`
			RunID      int64    `json:"run_id"`
			RunAttempt int      `json:"run_attempt"`
			Name       string   `json:"name"`
			Labels     []string `json:"labels"`
			RunnerName string   `json:"runner_name"`
			Conclusion string   `json:"conclusion"`
			HTMLURL    string   `json:"html_url"`
		} `json:"workflow_job"`
		Repository struct {
			FullName string `json:"full_name"`
			Private  bool   `json:"private"`
		} `json:"repository"`
	}
	if json.Unmarshal(body, &p) != nil || p.Job.ID <= 0 || p.Repository.FullName == "" {
		return nil, labels.Decision{}, errPayload
	}
	d := m.Labels.Get().Match(p.Job.Labels)
	if !d.Ours {
		return nil, d, nil
	}
	ev := &store.JobEvent{Action: p.Action, ExternalID: p.Job.ID, RunID: p.Job.RunID, RunAttempt: p.Job.RunAttempt,
		RepoFullName: p.Repository.FullName, RepoPrivate: p.Repository.Private, JobName: p.Job.Name,
		RunnerName: p.Job.RunnerName, Conclusion: p.Job.Conclusion, HTMLURL: p.Job.HTMLURL}
	if ev.Action == "queued" && !ev.RepoPrivate && c.covers(ev.RepoFullName) {
		fork, err := g.isFork(ctx, c, ev.RepoFullName, ev.RunID)
		if err != nil { // job ditahan, lalu dicek lagi oleh reconciler
			m.Log.Warn("cek fork gagal, dicoba lagi", "forge", c.id, "job", ev.ExternalID, "err", err)
		}
		ev.Fork, ev.Trusted = fork, err == nil && !fork
	}
	return ev, d, nil
}

func repoPath(repo string) string {
	o, n, _ := strings.Cut(repo, "/")
	return "/repos/" + url.PathEscape(o) + "/" + url.PathEscape(n)
}

var pullRef = regexp.MustCompile(`@refs/pull/(\d+)/`)

// isFork: Gitea tidak menyebut repo asal di workflow run, jadi dibaca dari pull request-nya.
// Event pull request yang nomornya tidak diketahui (mis. pull_request_target) dianggap dari fork.
func (g gitea) isFork(ctx context.Context, c *conn, repo string, runID int64) (bool, error) {
	var run struct {
		Event string `json:"event"`
		Path  string `json:"path"` // "ci.yml@refs/pull/7/head"
	}
	if err := g.api(ctx, c, http.MethodGet, fmt.Sprintf("%s/actions/runs/%d", repoPath(repo), runID), nil, &run); err != nil {
		return false, err
	}
	n := pullRef.FindStringSubmatch(run.Path)
	if n == nil {
		return strings.HasPrefix(run.Event, "pull_request"), nil
	}
	var pr struct {
		Head struct {
			Repo *struct {
				FullName string `json:"full_name"`
			} `json:"repo"`
		} `json:"head"`
	}
	if err := g.api(ctx, c, http.MethodGet, repoPath(repo)+"/pulls/"+n[1], nil, &pr); err != nil {
		return false, err
	}
	return pr.Head.Repo == nil || !strings.EqualFold(pr.Head.Repo.FullName, repo), nil
}

// register mendaftarkan runner dari controller, seperti `gitea-runner register`. Registration token
// bisa dipakai berulang kali, jadi tidak pernah dikirim ke VM.
func (g gitea) register(ctx context.Context, c *conn, t *store.JITTarget, vmID string) (*RunnerConfig, error) {
	var reg struct {
		Token string `json:"token"`
	}
	if err := g.api(ctx, c, http.MethodPost, repoPath(t.RepoFullName)+"/actions/runners/registration-token", nil, &reg); err != nil {
		return nil, fmt.Errorf("registration token: %w", err)
	}
	var out struct {
		Runner struct {
			ID        int64  `json:"id,string"` // int64 protobuf ditulis sebagai string
			UUID      string `json:"uuid"`
			Token     string `json:"token"`
			Ephemeral bool   `json:"ephemeral"`
		} `json:"runner"`
	}
	in := map[string]any{"name": vmID, "token": reg.Token, "version": "sky-runner", "labels": []string{t.Label}, "ephemeral": true}
	if err := c.call(ctx, "", http.MethodPost, "/api/actions/runner.v1.RunnerService/Register", in, &out); err != nil {
		return nil, fmt.Errorf("daftar runner: %w", err)
	}
	if !out.Runner.Ephemeral {
		_ = g.deleteRunner(context.WithoutCancel(ctx), c, t.RepoFullName, out.Runner.ID)
		return nil, errors.New("versi Gitea ini belum mendukung runner ephemeral")
	}
	return &RunnerConfig{ID: out.Runner.ID, UUID: out.Runner.UUID, Token: out.Runner.Token}, nil
}

func (g gitea) deleteRunner(ctx context.Context, c *conn, repo string, id int64) error {
	return g.api(ctx, c, http.MethodDelete, fmt.Sprintf("%s/actions/runners/%d", repoPath(repo), id), nil, nil)
}

func (gitea) oauth() oauth {
	return oauth{"/login/oauth/authorize", "/login/oauth/access_token", "read:user write:repository"}
}

func (g gitea) me(ctx context.Context, c *conn) (int64, string, error) {
	var u struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	err := g.api(ctx, c, http.MethodGet, "/user", nil, &u)
	return u.ID, u.Login, err
}

type giteaRepo struct {
	ID          int64  `json:"id"`
	FullName    string `json:"full_name"`
	Private     bool   `json:"private"`
	Archived    bool   `json:"archived"`
	HasActions  *bool  `json:"has_actions"`
	Permissions struct {
		Admin bool `json:"admin"`
	} `json:"permissions"`
}

func (g gitea) repos(ctx context.Context, c *conn) ([]Repo, error) {
	out := []Repo{}
	// Halaman kosong menandai akhir: server boleh memberi kurang dari limit yang diminta.
	for page := 1; page <= 20; page++ {
		var l []giteaRepo
		if err := g.api(ctx, c, http.MethodGet, fmt.Sprintf("/user/repos?limit=50&page=%d", page), nil, &l); err != nil {
			return nil, err
		}
		if len(l) == 0 {
			break
		}
		for _, r := range l {
			if r.Permissions.Admin && !r.Archived && (r.HasActions == nil || *r.HasActions) {
				out = append(out, Repo{ID: r.ID, Name: r.FullName, Private: r.Private})
			}
		}
	}
	return out, nil
}

func (g gitea) repo(ctx context.Context, c *conn, id int64) (Repo, error) {
	var r giteaRepo
	err := g.api(ctx, c, http.MethodGet, fmt.Sprintf("/repositories/%d", id), nil, &r)
	return Repo{ID: r.ID, Name: r.FullName, Private: r.Private}, err
}

func (g gitea) addHook(ctx context.Context, c *conn, r Repo, url, secret string) (int64, error) {
	var h struct {
		ID     int64    `json:"id"`
		Events []string `json:"events"`
	}
	in := map[string]any{"type": "gitea", "active": true, "events": []string{"workflow_job"},
		"config": map[string]string{"url": url, "content_type": "json", "secret": secret}}
	if err := g.api(ctx, c, http.MethodPost, repoPath(r.Name)+"/hooks", in, &h); err != nil {
		return 0, err
	}
	if !slices.Contains(h.Events, "workflow_job") { // server lama mengabaikan event yang tidak dikenalnya
		_ = g.deleteHook(ctx, c, r, h.ID)
		return 0, invalid("versi Gitea ini belum mengirim webhook job")
	}
	return h.ID, nil
}

func (g gitea) deleteHook(ctx context.Context, c *conn, r Repo, hook int64) error {
	return g.api(ctx, c, http.MethodDelete, fmt.Sprintf("%s/hooks/%d", repoPath(r.Name), hook), nil, nil)
}
