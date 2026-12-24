// Package github adalah client minimal GitHub App: JWT, installation token,
// JIT runner config, hapus runner, dan baca workflow run.
package github

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Client memegang private key App. Hanya controller yang boleh membuat Client.
type Client struct {
	appID      int64
	key        *rsa.PrivateKey
	baseURL    string
	apiVersion string
	http       *http.Client
	now        func() time.Time

	mu     sync.Mutex
	tokens map[int64]cachedToken // per installation
}

type cachedToken struct {
	token     string
	expiresAt time.Time
}

// APIError membawa status HTTP supaya pemanggil bisa membedakan 404/422/403.
type APIError struct {
	Status int
	Method string
	Path   string
	Body   string // dipotong, tidak pernah berisi secret kita
}

func (e *APIError) Error() string {
	return fmt.Sprintf("github %s %s: %d %s", e.Method, e.Path, e.Status, e.Body)
}

// IsStatus mengecek kode status dari error API.
func IsStatus(err error, status int) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == status
}

// New mem-parse private key PEM (PKCS#1 dari GitHub, atau PKCS#8).
func New(appID int64, privateKeyPEM []byte, baseURL, apiVersion string) (*Client, error) {
	block, _ := pem.Decode(privateKeyPEM)
	if block == nil {
		return nil, errors.New("github: private key bukan PEM")
	}
	var key *rsa.PrivateKey
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		key = k
	} else if k8, err8 := x509.ParsePKCS8PrivateKey(block.Bytes); err8 == nil {
		rk, ok := k8.(*rsa.PrivateKey)
		if !ok {
			return nil, errors.New("github: private key bukan RSA")
		}
		key = rk
	} else {
		return nil, fmt.Errorf("github: parse private key: %w", err)
	}
	return &Client{
		appID: appID, key: key, baseURL: baseURL, apiVersion: apiVersion,
		http:   &http.Client{Timeout: 15 * time.Second},
		now:    time.Now,
		tokens: map[int64]cachedToken{},
	}, nil
}

// appJWT membuat JWT RS256 untuk autentikasi sebagai App. Ditulis manual dengan
// crypto/rsa karena hanya butuh satu algoritma; tidak perlu library JWT.
func (c *Client) appJWT() (string, error) {
	now := c.now()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{
		"iat": now.Add(-60 * time.Second).Unix(), // toleransi clock skew, saran docs GitHub
		"exp": now.Add(9 * time.Minute).Unix(),   // maksimum 10 menit
		"iss": strconv.FormatInt(c.appID, 10),
	})
	signing := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.key, crypto.SHA256, sum[:])
	if err != nil {
		return "", err
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// installationToken mengembalikan token instalasi dari cache, atau meminta yang baru
// bila sisa umurnya < 5 menit.
func (c *Client) installationToken(ctx context.Context, installationID int64) (string, error) {
	c.mu.Lock()
	t, ok := c.tokens[installationID]
	c.mu.Unlock()
	if ok && c.now().Before(t.expiresAt.Add(-5*time.Minute)) {
		return t.token, nil
	}
	jwt, err := c.appJWT()
	if err != nil {
		return "", err
	}
	var out struct {
		Token     string    `json:"token"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	path := fmt.Sprintf("/app/installations/%d/access_tokens", installationID)
	if err := c.do(ctx, "Bearer "+jwt, http.MethodPost, path, nil, http.StatusCreated, &out); err != nil {
		return "", err
	}
	c.mu.Lock()
	c.tokens[installationID] = cachedToken{out.Token, out.ExpiresAt}
	c.mu.Unlock()
	return out.Token, nil
}

// AnyToken: token instalasi mana pun, untuk membaca data publik dengan batas API milik App.
func (c *Client) AnyToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	for _, t := range c.tokens {
		if c.now().Before(t.expiresAt.Add(-5 * time.Minute)) {
			c.mu.Unlock()
			return t.token, nil
		}
	}
	c.mu.Unlock()
	jwt, err := c.appJWT()
	if err != nil {
		return "", err
	}
	var l []struct {
		ID          int64      `json:"id"`
		SuspendedAt *time.Time `json:"suspended_at"`
	}
	if err := c.do(ctx, "Bearer "+jwt, http.MethodGet, "/app/installations?per_page=100", nil, http.StatusOK, &l); err != nil {
		return "", err
	}
	for _, i := range l {
		if i.SuspendedAt == nil {
			return c.installationToken(ctx, i.ID)
		}
	}
	return "", errors.New("github: App belum dipasang di akun mana pun")
}

// do mengirim request. auth sudah lengkap ("Bearer ..."). body nil berarti tanpa body.
func (c *Client) do(ctx context.Context, auth, method, path string, body any, want int, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", c.apiVersion)
	req.Header.Set("User-Agent", "sky-runner")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("github %s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != want {
		b := string(raw)
		if len(b) > 300 {
			b = b[:300]
		}
		return &APIError{Status: resp.StatusCode, Method: method, Path: path, Body: b}
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("github %s %s: decode: %w", method, path, err)
		}
	}
	return nil
}

func (c *Client) asInstallation(ctx context.Context, installationID int64, method, path string, body any, want int, out any) error {
	tok, err := c.installationToken(ctx, installationID)
	if err != nil {
		return err
	}
	return c.do(ctx, "Bearer "+tok, method, path, body, want, out)
}

// AppInfo memanggil GET /app dengan JWT: memastikan App ID dan private key cocok.
func (c *Client) AppInfo(ctx context.Context) (slug string, installations int, err error) {
	jwt, err := c.appJWT()
	if err != nil {
		return "", 0, err
	}
	var out struct {
		Slug               string `json:"slug"`
		InstallationsCount int    `json:"installations_count"`
	}
	if err := c.do(ctx, "Bearer "+jwt, http.MethodGet, "/app", nil, http.StatusOK, &out); err != nil {
		return "", 0, err
	}
	return out.Slug, out.InstallationsCount, nil
}
