// Package reconcile menjalankan loop perbaikan state controller (architecture §12).
package reconcile

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// GitHub adalah bagian client GitHub yang dibutuhkan reconciler.
type GitHub interface {
	DeleteRunner(ctx context.Context, s github.Scope, runnerID int64) error
	GetWorkflowRun(ctx context.Context, installationID int64, repo string, runID int64) (*github.WorkflowRun, error)
}

// Reconciler memperbaiki state yang tidak bisa diselesaikan oleh webhook saja.
type Reconciler struct {
	Store  *store.Store
	GitHub GitHub
	Forges *forge.Manager // tenant Gitea dan GitLab
	Log    *slog.Logger

	HeartbeatTimeout time.Duration // host dianggap unhealthy
	BootTimeout      time.Duration
	IdleTimeout      time.Duration // VM ready tanpa job

	// PurgeBackups menghapus cadangan sandbox yang sudah tidak ada; nil = cadangan mati.
	PurgeBackups func(context.Context) (int64, error)
}

// Run berjalan sampai ctx selesai. Setiap langkah independen: kegagalan satu
// langkah dicatat dan langkah lain tetap jalan.
func (r *Reconciler) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		r.Once(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Once menjalankan satu putaran (dipakai juga oleh test).
func (r *Reconciler) Once(ctx context.Context) {
	step := func(name string, f func() (int64, error)) {
		n, err := f()
		if err != nil {
			r.Log.Error("reconcile gagal", "step", name, "err", err)
		} else if n > 0 {
			r.Log.Info("reconcile", "step", name, "count", n)
		}
	}
	step("expire_leases", func() (int64, error) { return r.Store.ExpireLeases(ctx) })
	step("unhealthy_hosts", func() (int64, error) { return r.Store.MarkUnhealthyHosts(ctx, r.HeartbeatTimeout) })
	step("stop_stale_vms", func() (int64, error) { return r.Store.StopStaleVMs(ctx, r.BootTimeout, r.IdleTimeout) })
	step("sandboxes", func() (int64, error) { return r.Store.ReconcileSandboxes(ctx, r.BootTimeout) })
	if r.PurgeBackups != nil {
		step("purge_backups", func() (int64, error) { return r.PurgeBackups(ctx) })
	}
	step("requeue_orphaned", func() (int64, error) { return r.Store.RequeueOrphanedRequests(ctx) })
	step("housekeeping", func() (int64, error) { return 0, r.Store.Housekeeping(ctx) })
	step("forge_tokens", func() (int64, error) { return r.Forges.RefreshDue(ctx) })
	step("admission", func() (int64, error) { return r.admit(ctx) })
	step("runner_cleanup", func() (int64, error) { return r.cleanRunners(ctx) })
}

// admit menjalankan kebijakan fork untuk job repo publik (security-model §7).
func (r *Reconciler) admit(ctx context.Context) (int64, error) {
	pending, err := r.Store.PendingAdmissions(ctx, 20)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, a := range pending {
		fork, err := r.isFork(ctx, a)
		if err != nil {
			if github.IsStatus(err, http.StatusNotFound) {
				err = r.Store.RejectAdmission(ctx, a, "workflow run tidak ditemukan")
			}
			if err != nil {
				r.Log.Warn("cek fork gagal, dicoba lagi", "job", a.JobID, "err", err)
			}
			continue
		}
		if fork {
			if err := r.Store.RejectAdmission(ctx, a, "job dari fork ditolak (allow_fork_jobs=false)"); err != nil {
				return n, err
			}
			r.Log.Warn("job dari fork ditolak", "job", a.JobID, "repo", a.Repo)
		} else if err := r.Store.Admit(ctx, a.RequestID); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func (r *Reconciler) isFork(ctx context.Context, a store.Admission) (bool, error) {
	if a.Provider != store.ProviderGitHub {
		return r.Forges.IsFork(ctx, a.InstallationID, a.Repo, a.RunID)
	}
	run, err := r.GitHub.GetWorkflowRun(ctx, a.InstallationID, a.Repo, a.RunID)
	if err != nil {
		return false, err
	}
	return run.IsFromFork(), nil
}

func (r *Reconciler) cleanRunners(ctx context.Context) (int64, error) {
	list, err := r.Store.RunnersToClean(ctx, 50)
	if err != nil {
		return 0, err
	}
	var n int64
	for _, c := range list {
		scope := github.Scope{InstallationID: c.InstallationID}
		if c.AccountType == "Organization" {
			scope.Org = c.AccountLogin
		} else {
			scope.Repo = c.Repo
		}
		if c.Provider != store.ProviderGitHub {
			err = r.Forges.DeleteRunner(ctx, c.InstallationID, c.Repo, c.RunnerID)
		} else {
			err = r.GitHub.DeleteRunner(ctx, scope, c.RunnerID)
		}
		if err != nil {
			r.Log.Warn("hapus runner gagal, dicoba lagi", "vm", c.VMID, "runner_id", c.RunnerID, "err", err)
			continue
		}
		if err := r.Store.MarkRunnerCleaned(ctx, c.VMID); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
