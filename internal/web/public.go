package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/httpx"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// registerPublic: kapasitas dan runner aktif terbuka tanpa login; log wajib login; plus sakelar pendaftaran.
func (c *Console) registerPublic(mux *http.ServeMux) {
	// Setiap log memanggil API GitHub memakai kuota instalasi yang juga dipakai untuk membuat runner.
	c.logLimit = httpx.NewLimiter(30, time.Minute)
	open := httpx.NewLimiter(120, time.Minute) // per IP, karena siapa pun bisa memanggilnya
	mux.Handle("GET /api/v1/capacity", open.Wrap(c.api(http.HandlerFunc(c.capacity))))
	mux.Handle("GET /api/v1/runners", open.Wrap(c.api(http.HandlerFunc(c.runners))))
	mux.Handle("GET /api/v1/logs/{id}", c.authedAny(c.jobLog))
	mux.Handle("PUT /api/v1/signup", c.authed(c.signupPut))
}

func (c *Console) signupPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Open *bool `json:"open"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Open == nil {
		jsonErr(w, http.StatusBadRequest, "isi open dengan true atau false")
		return
	}
	if st := c.GH.Status(); *in.Open && (c.OAuth == nil || !st.OAuthConfigured) {
		jsonErr(w, http.StatusConflict, "Isi dulu Client ID dan Client secret di halaman GitHub.")
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.SetOpenSignup(ctx, *in.Open); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("pendaftaran lewat github diubah", "open", *in.Open, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]bool{"open": *in.Open})
}

func (c *Console) capacity(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, []string{"hosts", "jobs"}, func(ctx context.Context) (any, error) { return c.A.Capacity(ctx) })
}

func (c *Console) runners(w http.ResponseWriter, r *http.Request) {
	c.cached(w, r, 0, []string{"jobs"}, func(ctx context.Context) (any, error) { return c.A.PublicRunners(ctx, liveFilter(r)) })
}

// mayReadLog: repo publik untuk semua user; repo privat hanya untuk pemilik akun, atau anggota
// organisasi yang punya akses ke repo itu di GitHub. Admin konsol tidak dikecualikan.
func (c *Console) mayReadLog(ctx context.Context, userID int64, j *store.JobRow) (bool, error) {
	if !j.Private { // repo bisa dijadikan privat setelah job berjalan, jadi tanya lagi
		private, err := c.GH.RepoPrivate(ctx, j.InstallationID, j.Repo)
		if err != nil || !private {
			return err == nil, err
		}
	}
	a, err := c.A.PrivateAccess(ctx, userID, j.InstallationID)
	if err != nil || a.Owner || !a.Member {
		return a.Owner, err
	}
	return c.GH.CanReadRepo(ctx, j.InstallationID, j.Repo, a.Login, a.GitHubID)
}

func (c *Console) jobLog(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	u := c.user(r)
	if u == nil {
		jsonErr(w, http.StatusUnauthorized, "belum masuk")
		return
	}
	if !c.logLimit.Allow(strconv.FormatInt(u.ID, 10), time.Now()) {
		w.Header().Set("Retry-After", "60")
		jsonErr(w, http.StatusTooManyRequests, "Terlalu sering membuka log. Coba lagi sebentar.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second) // di bawah WriteTimeout server
	defer cancel()
	j, _, err := c.A.JobDetail(ctx, id)
	if err != nil {
		c.fail(w, err)
		return
	}
	if j.Provider != store.ProviderGitHub {
		// shortcut: log Gitea dan GitLab dibuka di platformnya, ambil lewat API bila pengguna konsol sudah bisa dikaitkan ke sana
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ok, err := c.mayReadLog(ctx, u.ID, j)
	if err != nil {
		c.logFail(w, j.ID, err)
		return
	}
	if !ok {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan") // sama dengan job yang tidak ada
		return
	}
	l := &github.JobLog{Steps: []github.JobStep{}}
	if j.StartedAt != nil { // belum mulai: GitHub belum punya apa-apa
		if l, err = c.GH.JobLog(ctx, j.InstallationID, j.Repo, j.ID); err != nil {
			c.logFail(w, j.ID, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, struct {
		*github.JobLog
		Job map[string]any `json:"job"`
	}{l, map[string]any{"id": j.ID, "repo": j.Repo, "workflow": j.Workflow, "name": j.Name, "label": j.Label,
		"status": j.Status, "conclusion": j.Conclusion, "private": j.Private, "url": c.jobURL(j),
		"queued_at": j.QueuedAt, "started_at": j.StartedAt, "completed_at": j.CompletedAt}})
}

func (c *Console) logFail(w http.ResponseWriter, job int64, err error) {
	c.Log.Warn("ambil log job gagal", "job", job, "err", err)
	msg := "GitHub tidak memberi log ini. Coba lagi sebentar."
	switch {
	case errors.Is(err, github.ErrNotConfigured):
		msg = "GitHub App belum dihubungkan."
	case github.IsStatus(err, http.StatusForbidden):
		msg = "GitHub App belum punya izin Actions: Read-only, atau kuota API GitHub habis."
	case github.IsStatus(err, http.StatusNotFound):
		msg = "Job, repo, atau pemasangan GitHub App ini sudah tidak ada di GitHub."
	}
	jsonErr(w, http.StatusBadGateway, msg)
}
