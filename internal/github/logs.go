package github

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// maxLog: hanya ujung log yang dikirim ke browser; galat hampir selalu di akhir.
const maxLog = 2 << 20

// JobStep adalah satu langkah job; statusnya sudah tersedia selama job berjalan.
type JobStep struct {
	Number      int        `json:"number"`
	Name        string     `json:"name"`
	Status      string     `json:"status"`
	Conclusion  string     `json:"conclusion"`
	StartedAt   *time.Time `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at"`
}

// JobLog: langkah job, dan log-nya bila job sudah selesai.
type JobLog struct {
	Steps     []JobStep `json:"steps"`
	Log       string    `json:"log"`
	Ready     bool      `json:"ready"`     // GitHub baru memberi log setelah job selesai
	Truncated bool      `json:"truncated"` // hanya ujung log yang dikirim
}

// RepoPrivate: GET /repos/{owner}/{repo}. Repo internal (Enterprise) juga dihitung privat.
func (c *Client) RepoPrivate(ctx context.Context, installationID int64, repo string) (bool, error) {
	var out struct {
		Private    *bool  `json:"private"`
		Visibility string `json:"visibility"`
	}
	if err := c.asInstallation(ctx, installationID, http.MethodGet, "/repos/"+repo, nil, http.StatusOK, &out); err != nil {
		return true, err
	}
	return out.Private == nil || *out.Private || (out.Visibility != "" && out.Visibility != "public"), nil
}

// CanReadRepo: apakah akun GitHub ini masih punya akses ke repo. ID ikut dicocokkan karena
// nama akun bisa diganti lalu dipakai orang lain.
func (c *Client) CanReadRepo(ctx context.Context, installationID int64, repo, login string, userID int64) (bool, error) {
	var out struct {
		Permission string `json:"permission"`
		User       struct {
			ID int64 `json:"id"`
		} `json:"user"`
	}
	err := c.asInstallation(ctx, installationID, http.MethodGet, "/repos/"+repo+"/collaborators/"+login+"/permission", nil, http.StatusOK, &out)
	if IsStatus(err, http.StatusNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	switch out.Permission {
	case "admin", "write", "read":
		return userID != 0 && out.User.ID == userID, nil
	}
	return false, nil
}

// JobLog mengambil langkah job dan, bila job sudah selesai, log-nya.
func (c *Client) JobLog(ctx context.Context, installationID int64, repo string, jobID int64) (*JobLog, error) {
	path := fmt.Sprintf("/repos/%s/actions/jobs/%d", repo, jobID)
	var job struct {
		Status string    `json:"status"`
		Steps  []JobStep `json:"steps"`
	}
	if err := c.asInstallation(ctx, installationID, http.MethodGet, path, nil, http.StatusOK, &job); err != nil {
		return nil, err
	}
	out := &JobLog{Steps: job.Steps}
	if out.Steps == nil {
		out.Steps = []JobStep{}
	}
	if job.Status != "completed" {
		return out, nil
	}
	tok, err := c.installationToken(ctx, installationID)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path+"/logs", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", c.apiVersion)
	req.Header.Set("User-Agent", "sky-runner")
	// GitHub mengalihkan ke penyimpanan lain; net/http membuang Authorization saat host berganti.
	resp, err := (&http.Client{Transport: c.http.Transport}).Do(req) // batas waktu dari ctx, log bisa besar
	if err != nil {
		return nil, fmt.Errorf("github: ambil log job %d gagal", jobID) // err memuat URL bertanda tangan
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusGone: // belum diunggah, atau sudah dihapus GitHub
		return out, nil
	default:
		return nil, &APIError{Status: resp.StatusCode, Method: http.MethodGet, Path: path + "/logs"}
	}
	t := &tail{max: maxLog}
	if _, err := io.Copy(t, resp.Body); err != nil {
		return nil, fmt.Errorf("github: baca log job %d terputus", jobID)
	}
	b := t.last()
	if t.cut { // mulai dari baris utuh
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		}
	}
	out.Log, out.Truncated, out.Ready = strings.ToValidUTF8(string(b), "\uFFFD"), t.cut, true
	return out, nil
}

// tail menyimpan paling banyak max byte terakhir tanpa menampung seluruh isi.
type tail struct {
	max int
	buf []byte
	cut bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*t.max {
		t.buf = append(t.buf[:0], t.last()...)
	}
	return len(p), nil
}

func (t *tail) last() []byte {
	if len(t.buf) > t.max {
		t.cut = true
		return t.buf[len(t.buf)-t.max:]
	}
	return t.buf
}
