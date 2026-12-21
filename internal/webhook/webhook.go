// Package webhook menerima webhook GitHub: verifikasi HMAC, idempotency, dan
// penerjemahan event workflow_job ke store.
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

// MaxBody membatasi payload. workflow_job jauh lebih kecil; batas GitHub 25 MB
// terlalu longgar untuk endpoint publik.
const MaxBody = 1 << 20

// VerifySignature memeriksa header X-Hub-Signature-256 ("sha256=<hex>") terhadap
// body mentah dengan perbandingan constant-time.
func VerifySignature(secret []byte, body []byte, header string) bool {
	sig, ok := strings.CutPrefix(header, "sha256=")
	if !ok {
		return false
	}
	got, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// Store adalah bagian store yang dipakai handler (diganti fake di unit test).
type Store interface {
	ApplyWorkflowJob(ctx context.Context, ev store.JobEvent, d labels.Decision) (store.Outcome, string, error)
	SetTenantSuspended(ctx context.Context, guid string, installationID int64, suspended bool) (bool, error)
}

// Handler adalah http.Handler untuk POST /webhook.
type Handler struct {
	Secret []byte
	// SecretFunc, bila diisi, dipakai menggantikan Secret (kredensial yang bisa
	// diubah dari konsol). Kosong = GitHub App belum dikonfigurasi (503).
	SecretFunc func() []byte
	Labels     *labels.Holder
	Store      Store
	Log        *slog.Logger
}

var guidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type payload struct {
	Action      string `json:"action"`
	WorkflowJob *struct {
		ID           int64    `json:"id"`
		RunID        int64    `json:"run_id"`
		RunAttempt   int      `json:"run_attempt"`
		WorkflowName string   `json:"workflow_name"`
		Name         string   `json:"name"`
		Labels       []string `json:"labels"`
		RunnerName   *string  `json:"runner_name"`
		Conclusion   *string  `json:"conclusion"`
	} `json:"workflow_job"`
	Repository *struct {
		FullName string `json:"full_name"`
		Private  bool   `json:"private"`
		Owner    struct {
			Login string `json:"login"`
			Type  string `json:"type"`
		} `json:"owner"`
	} `json:"repository"`
	Installation *struct {
		ID int64 `json:"id"`
	} `json:"installation"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	secret := h.Secret
	if h.SecretFunc != nil {
		secret = h.SecretFunc()
	}
	// Secret kosong tidak boleh lolos: HMAC dengan kunci kosong bisa dipalsukan siapa saja.
	if len(secret) == 0 {
		http.Error(w, "GitHub App belum dikonfigurasi", http.StatusServiceUnavailable)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBody))
	if err != nil {
		http.Error(w, "body terlalu besar", http.StatusRequestEntityTooLarge)
		return
	}
	// Signature dulu, sebelum parse JSON atau menyentuh database.
	if !VerifySignature(secret, body, r.Header.Get("X-Hub-Signature-256")) {
		h.Log.Warn("webhook signature tidak valid", "remote", r.RemoteAddr)
		http.Error(w, "signature tidak valid", http.StatusUnauthorized)
		return
	}
	event := r.Header.Get("X-GitHub-Event")
	guid := r.Header.Get("X-GitHub-Delivery")
	if !guidRe.MatchString(guid) {
		http.Error(w, "X-GitHub-Delivery tidak valid", http.StatusBadRequest)
		return
	}
	log := h.Log.With("event", event, "delivery", guid)

	switch event {
	case "ping":
		w.WriteHeader(http.StatusOK)
		return
	case "workflow_job", "installation":
	default:
		w.WriteHeader(http.StatusAccepted) // tidak dilanggan, abaikan
		return
	}

	var p payload
	if err := json.Unmarshal(body, &p); err != nil || p.Installation == nil || p.Installation.ID == 0 {
		http.Error(w, "payload tidak valid", http.StatusBadRequest)
		return
	}

	if event == "installation" {
		var suspended bool
		switch p.Action {
		case "deleted", "suspend":
			suspended = true
		case "unsuspend":
		default:
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if _, err := h.Store.SetTenantSuspended(r.Context(), guid, p.Installation.ID, suspended); err != nil {
			log.Error("gagal memproses installation", "err", err)
			http.Error(w, "internal error", http.StatusInternalServerError) // GitHub bisa redeliver
			return
		}
		log.Info("status tenant diperbarui", "installation", p.Installation.ID, "suspended", suspended)
		w.WriteHeader(http.StatusAccepted)
		return
	}

	if p.WorkflowJob == nil || p.Repository == nil || p.WorkflowJob.ID == 0 {
		http.Error(w, "payload workflow_job tidak lengkap", http.StatusBadRequest)
		return
	}
	d := h.Labels.Get().Match(p.WorkflowJob.Labels)
	if !d.Ours {
		// Job untuk runner lain (mis. ubuntu-latest): tidak dicatat sama sekali.
		w.WriteHeader(http.StatusAccepted)
		return
	}
	ev := store.JobEvent{
		DeliveryGUID:   guid,
		Action:         p.Action,
		InstallationID: p.Installation.ID,
		OwnerLogin:     p.Repository.Owner.Login,
		OwnerType:      p.Repository.Owner.Type,
		RepoFullName:   p.Repository.FullName,
		RepoPrivate:    p.Repository.Private,
		JobID:          p.WorkflowJob.ID,
		RunID:          p.WorkflowJob.RunID,
		RunAttempt:     p.WorkflowJob.RunAttempt,
		WorkflowName:   p.WorkflowJob.WorkflowName,
		JobName:        p.WorkflowJob.Name,
		RunnerName:     deref(p.WorkflowJob.RunnerName),
		Conclusion:     deref(p.WorkflowJob.Conclusion),
	}
	if ev.OwnerType != "User" && ev.OwnerType != "Organization" {
		http.Error(w, "owner.type tidak dikenal", http.StatusBadRequest)
		return
	}
	out, reason, err := h.Store.ApplyWorkflowJob(r.Context(), ev, d)
	if err != nil {
		log.Error("gagal memproses workflow_job", "job", ev.JobID, "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	attrs := []any{"action", ev.Action, "job", ev.JobID, "repo", ev.RepoFullName, "label", d.Label, "outcome", out}
	switch {
	case out == store.OutRejected:
		log.Warn("job ditolak", append(attrs, "reason", reason)...)
	case reason != "":
		log.Warn("perhatian", append(attrs, "note", reason)...)
	default:
		log.Info("workflow_job", attrs...)
	}
	w.WriteHeader(http.StatusAccepted)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
