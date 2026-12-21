package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

func sign(secret, body string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(body))
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"a":1}`)
	good := sign("s3cret", string(body))
	cases := map[string]bool{
		good:                                true,
		sign("wrong", `{"a":1}`):            false,
		sign("s3cret", `{"a":2}`):           false,
		strings.TrimPrefix(good, "sha256="): false, // tanpa prefix
		"sha256=zz":                         false,
		"":                                  false,
		"sha1=" + good[7:]:                  false,
	}
	for h, want := range cases {
		if got := VerifySignature([]byte("s3cret"), body, h); got != want {
			t.Errorf("VerifySignature(%q) = %v, want %v", h, got, want)
		}
	}
}

type fakeStore struct {
	jobs      []store.JobEvent
	suspended map[int64]bool
}

func (f *fakeStore) ApplyWorkflowJob(_ context.Context, ev store.JobEvent, d labels.Decision) (store.Outcome, string, error) {
	f.jobs = append(f.jobs, ev)
	if d.Reject != "" {
		return store.OutRejected, d.Reject, nil
	}
	return store.OutQueued, "", nil
}

func (f *fakeStore) SetTenantSuspended(_ context.Context, _ string, id int64, s bool) (bool, error) {
	f.suspended[id] = s
	return false, nil
}

const jobPayload = `{"action":"queued","workflow_job":{"id":11,"run_id":5,"run_attempt":1,"workflow_name":"ci","name":"build",
 "labels":["LABEL"],"runner_name":null,"conclusion":null},
 "repository":{"full_name":"acme/app","private":true,"owner":{"login":"acme","type":"Organization"}},
 "installation":{"id":77}}`

func TestHandler(t *testing.T) {
	ls, err := labels.Load("../../config/labels.yaml")
	if err != nil {
		t.Fatal(err)
	}
	fs := &fakeStore{suspended: map[int64]bool{}}
	h := &Handler{Secret: []byte("s3cret"), Labels: labels.NewHolder(ls), Store: fs,
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	const guid = "72d3162e-cc78-11e3-81ab-4c9367dc0958"

	send := func(event, body, sig, delivery string) int {
		r := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(body))
		r.Header.Set("X-GitHub-Event", event)
		r.Header.Set("X-GitHub-Delivery", delivery)
		r.Header.Set("X-Hub-Signature-256", sig)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	ours := strings.Replace(jobPayload, "LABEL", "sky-runner-small", 1)
	other := strings.Replace(jobPayload, "LABEL", "ubuntu-latest", 1)

	if c := send("workflow_job", ours, sign("salah", ours), guid); c != 401 {
		t.Fatalf("signature salah: %d", c)
	}
	if len(fs.jobs) != 0 {
		t.Fatal("store tidak boleh disentuh tanpa signature valid")
	}
	if c := send("workflow_job", ours, sign("s3cret", ours), "bukan-guid"); c != 400 {
		t.Fatalf("delivery tidak valid: %d", c)
	}
	if c := send("ping", `{}`, sign("s3cret", `{}`), guid); c != 200 {
		t.Fatalf("ping: %d", c)
	}
	if c := send("workflow_job", other, sign("s3cret", other), guid); c != 202 || len(fs.jobs) != 0 {
		t.Fatalf("job runner lain harus diabaikan: %d, %d", c, len(fs.jobs))
	}
	if c := send("workflow_job", ours, sign("s3cret", ours), guid); c != 202 || len(fs.jobs) != 1 {
		t.Fatalf("job kita: %d, %d", c, len(fs.jobs))
	}
	got := fs.jobs[0]
	if got.JobID != 11 || got.InstallationID != 77 || got.OwnerType != "Organization" || got.RepoFullName != "acme/app" || got.DeliveryGUID != guid {
		t.Fatalf("event = %+v", got)
	}
	big := strings.Repeat("x", MaxBody+1)
	if c := send("workflow_job", big, sign("s3cret", big), guid); c != 413 {
		t.Fatalf("body besar: %d", c)
	}
	inst := `{"action":"suspend","installation":{"id":77}}`
	if c := send("installation", inst, sign("s3cret", inst), guid); c != 202 || !fs.suspended[77] {
		t.Fatalf("installation suspend: %d %v", c, fs.suspended)
	}
}

// Secret kosong (GitHub App belum dikonfigurasi) harus ditolak, bukan dianggap valid:
// HMAC dengan kunci kosong bisa dipalsukan siapa saja.
func TestEmptySecretRejected(t *testing.T) {
	body := []byte(`{}`)
	mac := hmac.New(sha256.New, nil)
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	h := &Handler{SecretFunc: func() []byte { return nil }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	req := httptest.NewRequest("POST", "/webhook", bytes.NewReader(body))
	req.Header.Set("X-Hub-Signature-256", sig)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, mau 503", rec.Code)
	}
}
