package github

import (
	"context"
	"fmt"
	"net/http"
)

// Scope menentukan level runner: organisasi (Org != "") atau satu repo.
type Scope struct {
	InstallationID int64
	Org            string // isi untuk instalasi di organisasi
	Repo           string // "owner/name", dipakai bila Org kosong (akun user)
}

func (s Scope) base() string {
	if s.Org != "" {
		return "/orgs/" + s.Org + "/actions/runners"
	}
	return "/repos/" + s.Repo + "/actions/runners"
}

// JITRequest adalah body generate-jitconfig.
type JITRequest struct {
	Name          string   `json:"name"`
	RunnerGroupID int64    `json:"runner_group_id"`
	Labels        []string `json:"labels"`
	WorkFolder    string   `json:"work_folder,omitempty"`
}

// JITConfig adalah respon 201. EncodedJITConfig adalah credential: jangan di-log
// atau disimpan ke database.
type JITConfig struct {
	Runner struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"runner"`
	EncodedJITConfig string `json:"encoded_jit_config"`
}

// GenerateJITConfig mendaftarkan runner ephemeral sekali pakai.
// POST /orgs/{org}/actions/runners/generate-jitconfig atau
// POST /repos/{owner}/{repo}/actions/runners/generate-jitconfig.
func (c *Client) GenerateJITConfig(ctx context.Context, s Scope, r JITRequest) (*JITConfig, error) {
	var out JITConfig
	if err := c.asInstallation(ctx, s.InstallationID, http.MethodPost, s.base()+"/generate-jitconfig", r, http.StatusCreated, &out); err != nil {
		return nil, err
	}
	if out.EncodedJITConfig == "" || out.Runner.ID == 0 {
		return nil, fmt.Errorf("github: respon generate-jitconfig tidak lengkap")
	}
	return &out, nil
}

// DeleteRunner menghapus registrasi runner. 404 dianggap sukses (sudah hilang,
// misalnya runner ephemeral yang sudah menyelesaikan job).
func (c *Client) DeleteRunner(ctx context.Context, s Scope, runnerID int64) error {
	err := c.asInstallation(ctx, s.InstallationID, http.MethodDelete, fmt.Sprintf("%s/%d", s.base(), runnerID), nil, http.StatusNoContent, nil)
	if IsStatus(err, http.StatusNotFound) {
		return nil
	}
	return err
}

// WorkflowRun berisi field yang dipakai untuk kebijakan fork (security-model §7).
type WorkflowRun struct {
	Event          string `json:"event"`
	HeadRepository *struct {
		FullName string `json:"full_name"`
		Fork     bool   `json:"fork"`
	} `json:"head_repository"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
}

// IsFromFork true bila run dipicu kode dari repo lain (PR dari fork).
// perlu dicek ulang: perilaku head_repository untuk event selain pull_request*.
func (w *WorkflowRun) IsFromFork() bool {
	return w.HeadRepository != nil && w.HeadRepository.FullName != w.Repository.FullName
}

// GetWorkflowRun: GET /repos/{owner}/{repo}/actions/runs/{run_id}.
func (c *Client) GetWorkflowRun(ctx context.Context, installationID int64, repo string, runID int64) (*WorkflowRun, error) {
	var out WorkflowRun
	path := fmt.Sprintf("/repos/%s/actions/runs/%d", repo, runID)
	if err := c.asInstallation(ctx, installationID, http.MethodGet, path, nil, http.StatusOK, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
