package forge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

type gitlab struct{}

func (gitlab) api(ctx context.Context, c *conn, method, path string, in, out any) error {
	return c.call(ctx, "Bearer "+c.token, method, "/api/v4"+path, in, out)
}

func (g gitlab) verify(ctx context.Context, c *conn) (string, string, error) {
	var tok struct {
		Scopes []string `json:"scopes"`
	}
	const need = "GitLab menolak token. Scope yang dibutuhkan: api"
	if err := g.api(ctx, c, http.MethodGet, "/personal_access_tokens/self", nil, &tok); isStatus(err, http.StatusUnauthorized, http.StatusForbidden) {
		return "", "", errors.New(need)
	} else if err != nil {
		return "", "", err
	}
	has := func(s string) bool { return slices.Contains(tok.Scopes, s) }
	if !has("api") && !(has("read_api") && has("create_runner") && has("manage_runner")) {
		return "", "", errors.New(need)
	}
	var ns struct {
		Kind     string `json:"kind"`
		FullPath string `json:"full_path"`
	}
	err := g.api(ctx, c, http.MethodGet, "/namespaces/"+url.PathEscape(c.owner), nil, &ns)
	switch {
	case isStatus(err, http.StatusNotFound):
		return "", "", errors.New("grup atau pengguna tidak ditemukan, atau token tidak punya akses ke sana")
	case err != nil:
		return "", "", err
	case ns.FullPath == "":
		return "", "", errors.New("server itu tidak menjawab seperti GitLab")
	case ns.Kind == "user":
		return ns.FullPath, "User", nil
	}
	return ns.FullPath, "Organization", nil
}

func (gitlab) signed(secret string, r *http.Request, _ []byte) bool {
	return subtle.ConstantTimeCompare([]byte(secret), []byte(r.Header.Get("X-Gitlab-Token"))) == 1
}

func (g gitlab) event(ctx context.Context, m *Manager, c *conn, r *http.Request, body []byte) (*store.JobEvent, labels.Decision, error) {
	if r.Header.Get("X-Gitlab-Event") != "Job Hook" {
		return nil, labels.Decision{}, nil
	}
	var p struct {
		ID         int64  `json:"build_id"`
		Name       string `json:"build_name"`
		Stage      string `json:"build_stage"`
		Status     string `json:"build_status"`
		Failure    string `json:"build_failure_reason"`
		PipelineID int64  `json:"pipeline_id"`
		ProjectID  int64  `json:"project_id"`
		Runner     *struct {
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
		} `json:"runner"`
		Project struct {
			Path       string `json:"path_with_namespace"`
			WebURL     string `json:"web_url"`
			Visibility int    `json:"visibility_level"` // 20 = publik
		} `json:"project"`
	}
	if json.Unmarshal(body, &p) != nil || p.ID <= 0 || p.Project.Path == "" {
		return nil, labels.Decision{}, errPayload
	}
	// Pipeline fork berjalan di project fork, jadi job di project ini selalu dijalankan anggotanya.
	ev := &store.JobEvent{ExternalID: p.ID, RunID: p.PipelineID, RunAttempt: 1, RepoFullName: p.Project.Path,
		RepoPrivate: p.Project.Visibility != 20, WorkflowName: p.Stage, JobName: p.Name, Trusted: true,
		HTMLURL: fmt.Sprintf("%s/-/jobs/%d", p.Project.WebURL, p.ID)}
	var tags []string
	if p.Runner != nil {
		ev.RunnerName, tags = p.Runner.Description, p.Runner.Tags
	}
	switch p.Status {
	case "pending":
		if !c.covers(p.Project.Path) {
			return ev, labels.Decision{}, nil // ditolak pemanggil
		}
		// Payload tidak memuat tag job, hanya tag runner yang sudah mengambilnya.
		var job struct {
			Tags []string `json:"tag_list"`
		}
		if err := g.api(ctx, c, http.MethodGet, fmt.Sprintf("/projects/%d/jobs/%d", p.ProjectID, p.ID), nil, &job); err != nil {
			return nil, labels.Decision{}, fmt.Errorf("baca tag job %d: %w", p.ID, err)
		}
		ev.Action = "queued"
		d := m.Labels.Get().Match(job.Tags)
		if !d.Ours {
			return nil, d, nil
		}
		return ev, d, nil
	case "running":
		ev.Action = "in_progress"
	case "success", "failed", "canceled", "skipped":
		ev.Action = "completed"
		ev.Conclusion = map[string]string{"success": "success", "failed": "failure", "canceled": "cancelled", "skipped": "skipped"}[p.Status]
		if p.Failure == "job_execution_timeout" {
			ev.Conclusion = "timed_out"
		}
	default: // created, manual, dan lainnya
		return nil, labels.Decision{}, nil
	}
	return ev, m.Labels.Get().Match(tags), nil // job yang tidak dikenal diabaikan store
}

func (g gitlab) register(ctx context.Context, c *conn, t *store.JITTarget, vmID string) (*RunnerConfig, error) {
	var project struct {
		ID int64 `json:"id"`
	}
	if err := g.api(ctx, c, http.MethodGet, "/projects/"+url.PathEscape(t.RepoFullName), nil, &project); err != nil {
		return nil, fmt.Errorf("baca project: %w", err)
	}
	var out struct {
		ID    int64  `json:"id"`
		Token string `json:"token"`
	}
	in := map[string]any{"runner_type": "project_type", "project_id": project.ID, "description": vmID, "tag_list": t.Label,
		"run_untagged": false, "locked": true, "maximum_timeout": max(t.TimeoutMinutes, 10) * 60} // GitLab menolak di bawah 10 menit
	if err := g.api(ctx, c, http.MethodPost, "/user/runners", in, &out); err != nil {
		return nil, fmt.Errorf("buat runner: %w", err)
	}
	return &RunnerConfig{ID: out.ID, Token: out.Token}, nil
}

func (g gitlab) deleteRunner(ctx context.Context, c *conn, _ string, id int64) error {
	return g.api(ctx, c, http.MethodDelete, fmt.Sprintf("/runners/%d", id), nil, nil)
}

func (gitlab) isFork(context.Context, *conn, string, int64) (bool, error) { return false, nil }

func (gitlab) oauth() oauth { return oauth{"/oauth/authorize", "/oauth/token", "api"} }

func (g gitlab) me(ctx context.Context, c *conn) (int64, string, error) {
	var u struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
	}
	err := g.api(ctx, c, http.MethodGet, "/user", nil, &u)
	return u.ID, u.Username, err
}

type gitlabProject struct {
	ID         int64  `json:"id"`
	Path       string `json:"path_with_namespace"`
	Visibility string `json:"visibility"`
	Builds     string `json:"builds_access_level"`
}

func (p gitlabProject) repo() Repo {
	return Repo{ID: p.ID, Name: p.Path, Private: p.Visibility != "public"}
}

func (g gitlab) repos(ctx context.Context, c *conn) ([]Repo, error) {
	out := []Repo{}
	for page := 1; page <= 10; page++ {
		var l []gitlabProject
		// 40 = Maintainer, peran terendah yang boleh memasang webhook dan membuat runner.
		if err := g.api(ctx, c, http.MethodGet, fmt.Sprintf("/projects?min_access_level=40&archived=false&per_page=100&page=%d", page), nil, &l); err != nil {
			return nil, err
		}
		for _, p := range l {
			if p.Builds != "disabled" {
				out = append(out, p.repo())
			}
		}
		if len(l) < 100 {
			break
		}
	}
	return out, nil
}

func (g gitlab) repo(ctx context.Context, c *conn, id int64) (Repo, error) {
	var p gitlabProject
	err := g.api(ctx, c, http.MethodGet, fmt.Sprintf("/projects/%d", id), nil, &p)
	return p.repo(), err
}

func (g gitlab) addHook(ctx context.Context, c *conn, r Repo, url, secret string) (int64, error) {
	var h struct {
		ID int64 `json:"id"`
	}
	in := map[string]any{"url": url, "token": secret, "job_events": true, "push_events": false, "enable_ssl_verification": true}
	err := g.api(ctx, c, http.MethodPost, fmt.Sprintf("/projects/%d/hooks", r.ID), in, &h)
	return h.ID, err
}

func (g gitlab) deleteHook(ctx context.Context, c *conn, r Repo, hook int64) error {
	return g.api(ctx, c, http.MethodDelete, fmt.Sprintf("/projects/%d/hooks/%d", r.ID, hook), nil, nil)
}
