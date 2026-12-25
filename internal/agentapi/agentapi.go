// Package agentapi adalah API HTTP antara host agent dan controller.
// Agent selalu memulai koneksi (pull); controller tidak pernah menghubungi host.
package agentapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/relay"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// JITIssuer menerbitkan dan menghapus runner (github.Client, atau fake di test).
type JITIssuer interface {
	GenerateJITConfig(ctx context.Context, s github.Scope, r github.JITRequest) (*github.JITConfig, error)
	DeleteRunner(ctx context.Context, s github.Scope, runnerID int64) error
}

// API memasang handler /agent/v1/*.
type API struct {
	Store *store.Store
	JIT   JITIssuer
	// Forges menerbitkan runner untuk tenant Gitea dan GitLab.
	Forges *forge.Manager
	Log    *slog.Logger
	// PollInterval: jeda antar percobaan claim saat long-poll.
	// ponytail: polling 1 detik per agent -> bila host banyak, ganti dengan LISTEN/NOTIFY.
	PollInterval time.Duration
	// Artifacts: unduhan sky-agent untuk installer; nil = route tidak dipasang.
	Artifacts *Artifacts
	// Base: base image VM yang diminta dari semua agent (Version kosong = tidak diatur).
	Base BaseImage
	// Relay menyambungkan sesi sandbox; nil = sandbox mati.
	Relay *relay.Hub
	// Backups: cadangan sandbox di penyimpanan S3; nil = mati.
	Backups *Backups
}

type ctxKey struct{}

func hostID(r *http.Request) string { return r.Context().Value(ctxKey{}).(string) }

// Register memasang route ke mux. register dibungkus rate limiter oleh pemanggil.
func (a *API) Register(mux *http.ServeMux, wrapRegister func(http.Handler) http.Handler) {
	mux.Handle("POST /agent/v1/register", wrapRegister(http.HandlerFunc(a.register)))
	mux.Handle("POST /agent/v1/heartbeat", a.auth(a.heartbeat))
	mux.Handle("POST /agent/v1/upgrade-result", a.auth(a.upgradeResult))
	mux.Handle("POST /agent/v1/goodbye", a.auth(a.goodbye))
	mux.Handle("POST /agent/v1/deregister", a.auth(a.deregister))
	mux.Handle("POST /agent/v1/stats", a.auth(a.stats))
	mux.Handle("POST /agent/v1/claim", a.auth(a.claim))
	mux.Handle("POST /agent/v1/vms/{id}/status", a.auth(a.status))
	mux.Handle("POST /agent/v1/vms/{id}/jitconfig", a.auth(a.jitconfig))
	mux.Handle("POST /agent/v1/base-image", a.auth(a.baseImage)) // agent sebelum image bisa dipilih
	mux.Handle("POST /agent/v1/images", a.auth(a.images))
	if a.Relay != nil {
		mux.Handle("GET /agent/v1/control", a.auth(func(w http.ResponseWriter, r *http.Request) { a.Relay.Control(w, r, hostID(r)) }))
		mux.Handle("GET /agent/v1/sessions/{id}", a.auth(func(w http.ResponseWriter, r *http.Request) {
			a.Relay.Session(w, r, hostID(r), r.PathValue("id"))
		}))
	}
	if a.Backups != nil {
		mux.Handle("POST /agent/v1/vms/{id}/backup", a.auth(a.backupSave))
		mux.Handle("POST /agent/v1/vms/{id}/backup/chunk", a.auth(a.backupChunk))
		mux.Handle("POST /agent/v1/vms/{id}/restore", a.auth(a.restoreInfo))
		mux.Handle("POST /agent/v1/vms/{id}/restore/chunk", a.auth(a.restoreChunk))
	}
	if a.Artifacts != nil {
		// Dibungkus limiter yang sama dengan register: join token bisa ditebak-tebak.
		mux.Handle("GET /agent/v1/artifacts", wrapRegister(a.authInstaller(a.artifactManifest)))
		mux.Handle("GET /agent/v1/artifacts/{name}", a.authInstaller(a.artifactFile))
	}
}

func (a *API) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !strings.HasPrefix(tok, "srh_") {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		id, err := a.Store.HostByToken(r.Context(), tok)
		if err != nil {
			if !errors.Is(err, store.ErrInvalidToken) {
				a.Log.Error("auth host", "err", err)
			}
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool { return decodeMax(w, r, v, 64<<10) }

func decodeMax(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		http.Error(w, "json tidak valid: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *API) storeError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.Error(w, err.Error(), http.StatusNotFound)
	case errors.Is(err, store.ErrConflict):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, store.ErrInvalidToken):
		http.Error(w, "token tidak valid", http.StatusUnauthorized)
	default:
		a.Log.Error(op, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

type registerReq struct {
	JoinToken string         `json:"join_token"`
	Host      store.HostInfo `json:"host"`
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var req registerReq
	if !decode(w, r, &req) {
		return
	}
	h := req.Host
	if h.Name == "" || len(h.Name) > 63 || h.VCPUTotal < 1 || h.MemoryMiBTotal < 1 || h.DiskGiBTotal < 1 {
		http.Error(w, "data host tidak valid", http.StatusBadRequest)
		return
	}
	id, tok, err := a.Store.RegisterHost(r.Context(), req.JoinToken, h)
	if err != nil {
		a.storeError(w, "register host", err)
		return
	}
	a.Log.Info("host terdaftar", "host", id, "name", h.Name, "vcpu", h.VCPUTotal, "memory_mib", h.MemoryMiBTotal)
	writeJSON(w, http.StatusCreated, map[string]string{"host_id": id, "host_token": tok})
}

type heartbeatReq struct {
	AgentVersion string   `json:"agent_version"`
	VMs          []string `json:"vms"` // id VM yang masih hidup di host
	// Asleep: sandbox yang tidur, hanya disknya yang ada di host.
	Asleep []string `json:"asleep"`
	// Host: kapasitas dan detail mesin terkini; opsional (agent lama tidak mengirim).
	Host *store.HostInfo `json:"host"`
}

// goodbye: agent berhenti dengan sengaja, jadi host langsung tampil mati.
func (a *API) goodbye(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.HostGoodbye(r.Context(), hostID(r)); err != nil {
		a.storeError(w, "goodbye", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// stats: ringkasan host untuk `sky-agent stats`.
func (a *API) stats(w http.ResponseWriter, r *http.Request) {
	st, err := a.Store.HostStats(r.Context(), hostID(r))
	if err != nil {
		a.storeError(w, "stats", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// deregister: agent melepaskan diri (`sky-agent unregister`). Sama dengan admin
// mencabut host: tokennya mati dan VM yang tersisa ditandai gagal.
func (a *API) deregister(w http.ResponseWriter, r *http.Request) {
	if err := a.Store.RevokeHost(r.Context(), hostID(r)); err != nil {
		a.storeError(w, "deregister", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) heartbeat(w http.ResponseWriter, r *http.Request) {
	var req heartbeatReq
	if !decode(w, r, &req) {
		return
	}
	if req.VMs == nil {
		req.VMs = []string{}
	}
	destroy, sleep, upgrade, err := a.Store.Heartbeat(r.Context(), hostID(r), req.AgentVersion, req.VMs, req.Asleep, req.Host)
	if err != nil {
		a.storeError(w, "heartbeat", err)
		return
	}
	if destroy == nil {
		destroy = []string{}
	}
	var backup []string
	if a.Backups != nil && len(req.Asleep) > 0 {
		if backup, err = a.Store.SandboxesToBackup(r.Context(), hostID(r)); err != nil {
			a.storeError(w, "heartbeat", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, struct {
		Destroy []string `json:"destroy"`
		Sleep   []string `json:"sleep,omitempty"`
		Upgrade bool     `json:"upgrade,omitempty"`
		Backup  []string `json:"backup,omitempty"`
	}{destroy, sleep, upgrade, backup})
}

// upgradeResult: agent selesai mencoba upgrade tanpa berganti versi (gagal, atau sudah terbaru).
func (a *API) upgradeResult(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Error string `json:"error"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Error != "" {
		a.Log.Warn("upgrade agent gagal", "host", hostID(r), "err", req.Error)
	}
	if err := a.Store.HostUpgradeResult(r.Context(), hostID(r), req.Error); err != nil {
		a.storeError(w, "upgrade result", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type claimReq struct {
	Free        store.Capacity `json:"free"`
	WaitSeconds int            `json:"wait_seconds"`
}

// claim adalah long-poll: tunggu sampai ada pekerjaan atau batas waktu (maks 25 detik,
// di bawah WriteTimeout server 30 detik).
func (a *API) claim(w http.ResponseWriter, r *http.Request) {
	var req claimReq
	if !decode(w, r, &req) {
		return
	}
	wait := time.Duration(min(max(req.WaitSeconds, 0), 25)) * time.Second
	deadline := time.Now().Add(wait)
	poll := a.PollInterval
	if poll <= 0 {
		poll = time.Second
	}
	for {
		vm, err := a.Store.Claim(r.Context(), hostID(r), req.Free)
		if err != nil {
			a.storeError(w, "claim", err)
			return
		}
		if vm != nil {
			a.Log.Info("VM di-claim", "host", hostID(r), "vm", vm.ID, "label", vm.Label)
			writeJSON(w, http.StatusOK, vm)
			return
		}
		if time.Now().Add(poll).After(deadline) {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(poll):
		}
	}
}

type statusReq struct {
	Status string `json:"status"`
	Reason string `json:"reason"`
}

func (a *API) status(w http.ResponseWriter, r *http.Request) {
	var req statusReq
	if !decode(w, r, &req) {
		return
	}
	vmID := r.PathValue("id")
	if err := a.Store.ReportVM(r.Context(), hostID(r), vmID, req.Status, req.Reason); err != nil {
		a.storeError(w, "laporan VM", err)
		return
	}
	a.Log.Info("status VM", "host", hostID(r), "vm", vmID, "status", req.Status, "reason", req.Reason)
	w.WriteHeader(http.StatusNoContent)
}

// jitconfig menerbitkan JIT config untuk VM yang sedang booting. Config tidak
// disimpan dan tidak di-log; hanya diteruskan ke agent pemilik VM.
func (a *API) jitconfig(w http.ResponseWriter, r *http.Request) {
	vmID := r.PathValue("id")
	t, err := a.Store.ReserveJIT(r.Context(), hostID(r), vmID)
	if err != nil {
		a.storeError(w, "jitconfig", err)
		return
	}
	scope := github.Scope{InstallationID: t.InstallationID}
	if t.AccountType == "Organization" {
		scope.Org = t.AccountLogin
	} else {
		scope.Repo = t.RepoFullName // akun user tidak punya runner level akun
	}
	var (
		cfg      string
		runnerID int64
		remove   func(context.Context) error
	)
	if t.Provider == store.ProviderGitHub {
		var jit *github.JITConfig
		if jit, err = a.JIT.GenerateJITConfig(r.Context(), scope, github.JITRequest{
			Name: vmID, RunnerGroupID: t.RunnerGroupID, Labels: []string{t.Label},
		}); err == nil {
			cfg, runnerID = jit.EncodedJITConfig, jit.Runner.ID
		}
		remove = func(ctx context.Context) error { return a.JIT.DeleteRunner(ctx, scope, runnerID) }
	} else {
		cfg, runnerID, err = a.Forges.Issue(r.Context(), t, vmID)
		remove = func(ctx context.Context) error {
			return a.Forges.DeleteRunner(ctx, t.InstallationID, t.RepoFullName, runnerID)
		}
	}
	if err != nil {
		a.Log.Error("config runner gagal dibuat", "vm", vmID, "provider", t.Provider, "installation", t.InstallationID, "err", err)
		http.Error(w, t.Provider+" menolak permintaan runner", http.StatusBadGateway)
		return
	}
	if err := a.Store.SetRunnerID(r.Context(), vmID, runnerID); err != nil {
		// Balapan dua permintaan untuk VM yang sama: runner kedua tidak tercatat di DB,
		// jadi reconciler tidak akan menemukannya. Hapus sekarang supaya tidak yatim.
		a.Log.Error("runner ganda untuk VM", "vm", vmID, "err", err)
		if derr := remove(context.WithoutCancel(r.Context())); derr != nil {
			a.Log.Error("gagal menghapus runner ganda", "vm", vmID, "runner_id", runnerID, "err", derr)
		}
		a.storeError(w, "jitconfig", err)
		return
	}
	a.Log.Info("JIT config diterbitkan", "vm", vmID, "provider", t.Provider, "runner_id", runnerID) // tanpa isi config
	writeJSON(w, http.StatusOK, map[string]string{"encoded_jit_config": cfg})
}
