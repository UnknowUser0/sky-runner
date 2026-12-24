package github

import (
	"context"
	"errors"
	"sync/atomic"
)

// ErrNotConfigured: GitHub App belum diisi lewat konsol web.
var ErrNotConfigured = errors.New("github app belum dikonfigurasi")

// Holder membungkus Client yang bisa dipasang kapan saja (setelah admin mengisi
// App ID dan private key di konsol), tanpa restart controller.
type Holder struct{ p atomic.Pointer[Client] }

func (h *Holder) Set(c *Client) { h.p.Store(c) }

func (h *Holder) client() (*Client, error) {
	if c := h.p.Load(); c != nil {
		return c, nil
	}
	return nil, ErrNotConfigured
}

func (h *Holder) GenerateJITConfig(ctx context.Context, s Scope, r JITRequest) (*JITConfig, error) {
	c, err := h.client()
	if err != nil {
		return nil, err
	}
	return c.GenerateJITConfig(ctx, s, r)
}

func (h *Holder) DeleteRunner(ctx context.Context, s Scope, runnerID int64) error {
	c, err := h.client()
	if err != nil {
		return err
	}
	return c.DeleteRunner(ctx, s, runnerID)
}

func (h *Holder) GetWorkflowRun(ctx context.Context, installationID int64, repo string, runID int64) (*WorkflowRun, error) {
	c, err := h.client()
	if err != nil {
		return nil, err
	}
	return c.GetWorkflowRun(ctx, installationID, repo, runID)
}

func (h *Holder) RepoPrivate(ctx context.Context, installationID int64, repo string) (bool, error) {
	c, err := h.client()
	if err != nil {
		return true, err
	}
	return c.RepoPrivate(ctx, installationID, repo)
}

func (h *Holder) CanReadRepo(ctx context.Context, installationID int64, repo, login string, userID int64) (bool, error) {
	c, err := h.client()
	if err != nil {
		return false, err
	}
	return c.CanReadRepo(ctx, installationID, repo, login, userID)
}

func (h *Holder) JobLog(ctx context.Context, installationID int64, repo string, jobID int64) (*JobLog, error) {
	c, err := h.client()
	if err != nil {
		return nil, err
	}
	return c.JobLog(ctx, installationID, repo, jobID)
}

func (h *Holder) AnyToken(ctx context.Context) (string, error) {
	c, err := h.client()
	if err != nil {
		return "", err
	}
	return c.AnyToken(ctx)
}

func (h *Holder) AppInfo(ctx context.Context) (string, int, error) {
	c, err := h.client()
	if err != nil {
		return "", 0, err
	}
	return c.AppInfo(ctx)
}

func (h *Holder) InstallationRepos(ctx context.Context, installationID int64) ([]Repo, error) {
	c, err := h.client()
	if err != nil {
		return nil, err
	}
	return c.InstallationRepos(ctx, installationID)
}
