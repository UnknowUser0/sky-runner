// Package ghconf menyimpan dan mengaktifkan kredensial GitHub App yang diisi
// admin lewat konsol web. Private key dan webhook secret terenkripsi di Postgres.
package ghconf

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/secretbox"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

const (
	keyAppID   = "github.app_id"
	keySlug    = "github.app_slug"
	keyPEM     = "github.private_key"
	keyWebhook = "github.webhook_secret"
)

type Manager struct {
	Store      *store.Store
	Box        *secretbox.Box
	Holder     *github.Holder
	APIURL     string
	APIVersion string

	mu      sync.RWMutex
	appID   int64
	slug    string
	webhook []byte
	env     bool // kredensial dari env/file (menimpa pengaturan konsol)
}

// UseEnv memasang kredensial dari env/file secret (instalasi lama, atau operator
// yang memang menyiapkan App sendiri). Pengaturan di konsol dikunci bila ini dipakai.
func (m *Manager) UseEnv(appID int64, pem, webhook string) error {
	c, err := github.New(appID, []byte(pem), m.APIURL, m.APIVersion)
	if err != nil {
		return err
	}
	m.Holder.Set(c)
	m.mu.Lock()
	m.appID, m.webhook, m.env = appID, []byte(webhook), true
	m.mu.Unlock()
	return nil
}

// Load membaca pengaturan dari database dan mengaktifkannya (bila lengkap).
func (m *Manager) Load(ctx context.Context) error {
	wh, err := m.open(ctx, keyWebhook)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.webhook = wh
	m.mu.Unlock()
	idRaw, err := m.Store.Setting(ctx, keyAppID)
	if err != nil || idRaw == nil {
		return err
	}
	pem, err := m.open(ctx, keyPEM)
	if err != nil || pem == nil {
		return err
	}
	id, err := strconv.ParseInt(string(idRaw), 10, 64)
	if err != nil {
		return err
	}
	c, err := github.New(id, pem, m.APIURL, m.APIVersion)
	if err != nil {
		return err
	}
	slug, _ := m.Store.Setting(ctx, keySlug)
	m.Holder.Set(c)
	m.mu.Lock()
	m.appID, m.slug = id, string(slug)
	m.mu.Unlock()
	return nil
}

func (m *Manager) open(ctx context.Context, key string) ([]byte, error) {
	v, err := m.Store.Setting(ctx, key)
	if err != nil || v == nil {
		return nil, err
	}
	return m.Box.Open(v, key)
}

// WebhookSecret dipakai handler webhook; kosong = belum dikonfigurasi.
func (m *Manager) WebhookSecret() []byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.webhook
}

type Status struct {
	Configured bool   `json:"configured"`
	AppID      int64  `json:"app_id,omitempty"`
	Slug       string `json:"slug,omitempty"`
	// Locked: kredensial datang dari env/file, jadi tidak bisa diubah dari konsol.
	Locked bool `json:"locked"`
}

func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return Status{Configured: m.appID > 0, AppID: m.appID, Slug: m.slug, Locked: m.env}
}

// WebhookSecretText mengembalikan webhook secret untuk disalin ke GitHub; dibuat
// sekali bila belum ada. Bila kredensial dari env, nilainya tidak ditampilkan.
func (m *Manager) WebhookSecretText(ctx context.Context) (string, error) {
	if m.Status().Locked {
		return "", nil
	}
	if s := m.WebhookSecret(); len(s) > 0 {
		return string(s), nil
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	secret := base64.RawURLEncoding.EncodeToString(b)
	sealed, err := m.Box.Seal([]byte(secret), keyWebhook)
	if err != nil {
		return "", err
	}
	if err := m.Store.PutSettings(ctx, map[string][]byte{keyWebhook: sealed}); err != nil {
		return "", err
	}
	m.mu.Lock()
	m.webhook = []byte(secret)
	m.mu.Unlock()
	return secret, nil
}

// ErrLocked: kredensial dikelola lewat env/file.
var ErrLocked = errors.New("kredensial GitHub App dikelola lewat env/file, bukan konsol")

// Connect memeriksa App ID + private key ke GitHub (GET /app), lalu menyimpan
// dan mengaktifkannya. Kunci yang salah ditolak sebelum disimpan.
func (m *Manager) Connect(ctx context.Context, appID int64, pem string) (string, error) {
	if m.Status().Locked {
		return "", ErrLocked
	}
	pem = strings.TrimSpace(pem)
	if appID <= 0 || !strings.HasPrefix(pem, "-----BEGIN") {
		return "", errors.New("isi App ID (angka) dan private key (.pem)")
	}
	c, err := github.New(appID, []byte(pem), m.APIURL, m.APIVersion)
	if err != nil {
		return "", err
	}
	slug, _, err := c.AppInfo(ctx)
	if err != nil {
		return "", fmt.Errorf("GitHub menolak App ID atau private key: %w", err)
	}
	sealed, err := m.Box.Seal([]byte(pem), keyPEM)
	if err != nil {
		return "", err
	}
	if err := m.Store.PutSettings(ctx, map[string][]byte{
		keyAppID: []byte(strconv.FormatInt(appID, 10)), keySlug: []byte(slug), keyPEM: sealed,
	}); err != nil {
		return "", err
	}
	m.Holder.Set(c)
	m.mu.Lock()
	m.appID, m.slug = appID, slug
	m.mu.Unlock()
	return slug, nil
}

// AppInfo memanggil GET /app dengan kredensial aktif (untuk `doctor`).
func (m *Manager) AppInfo(ctx context.Context) (string, int, error) {
	return m.Holder.AppInfo(ctx)
}
