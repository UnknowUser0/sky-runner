// Package agent berisi logika host agent: bicara dengan controller dan mengatur
// siklus hidup microVM lewat Runtime.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/coder/websocket"
)

// Capacity dan Job mencerminkan tipe JSON API controller (internal/store).
type Capacity struct {
	VCPU      int `json:"vcpu"`
	MemoryMiB int `json:"memory_mib"`
	DiskGiB   int `json:"disk_gib"`
}

type Job struct {
	Kind           string `json:"kind"` // "sandbox", atau kosong untuk job GitHub
	ID             string `json:"id"`
	Label          string `json:"label"`
	VCPU           int    `json:"vcpu"`
	MemoryMiB      int    `json:"memory_mib"`
	DiskGiB        int    `json:"disk_gib"`
	TimeoutMinutes int    `json:"timeout_minutes"`
	AllowForkJobs  bool   `json:"allow_fork_jobs"`
	Resume         bool   `json:"resume"`  // sandbox yang bangun dari tidur: pakai disk yang sudah ada
	Image          string `json:"image"`   // kosong dari controller lama: images.Default
	Disk           string `json:"disk"`    // kosong = disk utama
	Restore        bool   `json:"restore"` // disknya belum ada di host ini: pulihkan dari cadangan
}

// Report adalah kondisi mesin yang dikirim di setiap heartbeat: kapasitas VM
// (sudah dikurangi cadangan host) dan detail mesin sebagai JSON bebas.
type Report struct {
	Total Capacity
	// Disks: kapasitas VM tiap disk (kunci: Job.Disk). Total.DiskGiB adalah disk utama.
	Disks map[string]int
	Info  json.RawMessage
}

// Orders adalah perintah controller di jawaban heartbeat.
type Orders struct {
	Destroy []string `json:"destroy"`
	Sleep   []string `json:"sleep"` // sandbox yang ditidurkan: VM mati, disk disimpan
	Upgrade bool     `json:"upgrade"`
	Backup  []string `json:"backup"` // sandbox tidur yang perlu dicadangkan
}

// Controller adalah API controller yang dipakai Manager (diganti fake di test).
type Controller interface {
	// Heartbeat melapor VM yang hidup, sandbox yang tidur, serta kapasitas dan detail mesin terkini
	// (rep boleh nil).
	Heartbeat(ctx context.Context, version string, vms, asleep []string, rep *Report) (Orders, error)
	// UpgradeResult melaporkan akhir upgrade yang tidak me-restart agent (gagal, atau sudah terbaru).
	UpgradeResult(ctx context.Context, failure string) error
	// Goodbye memberi tahu controller bahwa agent berhenti dengan sengaja.
	Goodbye(ctx context.Context) error
	Claim(ctx context.Context, free Capacity, waitSeconds int) (*Job, error)
	Report(ctx context.Context, vmID, status, reason string) error
	JITConfig(ctx context.Context, vmID string) (string, error)

	// Cadangan sandbox (backup.go).
	UploadURL(ctx context.Context, id, chunk string) (string, error)
	DownloadURL(ctx context.Context, id, chunk string) (string, error)
	SaveBackup(ctx context.Context, id string, b Backup) error
	BackupFailed(ctx context.Context, id, reason string) error
	RestoreInfo(ctx context.Context, id string) (Backup, error)
}

// HTTPClient memanggil /agent/v1/* dengan token host.
type HTTPClient struct {
	BaseURL string
	Token   string
	HTTP    *http.Client
}

func NewHTTPClient(baseURL, token string) *HTTPClient {
	return &HTTPClient{
		BaseURL: strings.TrimRight(baseURL, "/"),
		Token:   token,
		HTTP:    &http.Client{Timeout: 40 * time.Second}, // > long-poll claim 25 detik
	}
}

// StatusError membawa kode HTTP dari controller.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string { return fmt.Sprintf("controller: %d %s", e.Code, e.Body) }

func (c *HTTPClient) post(ctx context.Context, path string, in, out any) (int, error) {
	b, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(b))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		return resp.StatusCode, &StatusError{resp.StatusCode, strings.TrimSpace(string(raw))}
	}
	if out != nil && resp.StatusCode != http.StatusNoContent {
		if err := json.Unmarshal(raw, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

// Dial membuka WebSocket ke controller untuk relay sandbox.
func (c *HTTPClient) Dial(ctx context.Context, path string) (*websocket.Conn, error) {
	ws, _, err := websocket.Dial(ctx, c.BaseURL+path, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + c.Token}}})
	return ws, err
}

// Register menukar join token dengan identitas host (dipakai `sky-agent register`).
func (c *HTTPClient) Register(ctx context.Context, joinToken, name string, total Capacity, version string, info json.RawMessage) (hostID, hostToken string, err error) {
	var out struct {
		HostID    string `json:"host_id"`
		HostToken string `json:"host_token"`
	}
	_, err = c.post(ctx, "/agent/v1/register", map[string]any{
		"join_token": joinToken,
		"host": map[string]any{"name": name, "vcpu_total": total.VCPU, "memory_mib_total": total.MemoryMiB,
			"disk_gib_total": total.DiskGiB, "agent_version": version, "info": info},
	}, &out)
	return out.HostID, out.HostToken, err
}

// Stats mengambil ringkasan host ini dari controller (`sky-agent stats`).
func (c *HTTPClient) Stats(ctx context.Context) (*hoststats.HostStats, error) {
	var out hoststats.HostStats
	if _, err := c.post(ctx, "/agent/v1/stats", struct{}{}, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Deregister melepas host ini dari controller (token langsung tidak berlaku).
func (c *HTTPClient) Deregister(ctx context.Context) error {
	_, err := c.post(ctx, "/agent/v1/deregister", struct{}{}, nil)
	return err
}

func (c *HTTPClient) Goodbye(ctx context.Context) error {
	_, err := c.post(ctx, "/agent/v1/goodbye", struct{}{}, nil)
	return err
}

func (c *HTTPClient) Heartbeat(ctx context.Context, version string, vms, asleep []string, rep *Report) (out Orders, err error) {
	if vms == nil {
		vms = []string{}
	}
	body := map[string]any{"agent_version": version, "vms": vms}
	if len(asleep) > 0 { // controller sebelum v0.8 menolak field yang tidak dikenalnya
		body["asleep"] = asleep
	}
	if rep != nil {
		body["host"] = map[string]any{"vcpu_total": rep.Total.VCPU, "memory_mib_total": rep.Total.MemoryMiB,
			"disk_gib_total": rep.Total.DiskGiB, "info": rep.Info}
	}
	_, err = c.post(ctx, "/agent/v1/heartbeat", body, &out)
	return out, err
}

func (c *HTTPClient) UpgradeResult(ctx context.Context, failure string) error {
	_, err := c.post(ctx, "/agent/v1/upgrade-result", map[string]string{"error": failure}, nil)
	return err
}

func (c *HTTPClient) Claim(ctx context.Context, free Capacity, wait int) (*Job, error) {
	var j Job
	code, err := c.post(ctx, "/agent/v1/claim", map[string]any{"free": free, "wait_seconds": wait}, &j)
	if err != nil || code == http.StatusNoContent {
		return nil, err
	}
	return &j, nil
}

func (c *HTTPClient) Report(ctx context.Context, vmID, status, reason string) error {
	_, err := c.post(ctx, "/agent/v1/vms/"+vmID+"/status", map[string]string{"status": status, "reason": reason}, nil)
	return err
}

func (c *HTTPClient) JITConfig(ctx context.Context, vmID string) (string, error) {
	var out struct {
		Config string `json:"encoded_jit_config"`
	}
	if _, err := c.post(ctx, "/agent/v1/vms/"+vmID+"/jitconfig", struct{}{}, &out); err != nil {
		return "", err
	}
	if out.Config == "" {
		return "", errors.New("controller: JIT config kosong")
	}
	return out.Config, nil
}
