package forge

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

// Masuk dengan GitLab dan Gitea (ADR-0008): aplikasi OAuth milik admin, akun pengguna, dan repo yang mereka aktifkan.

// ErrNoApp: admin belum menyambungkan aplikasi OAuth platform ini.
var ErrNoApp = errors.New("login belum diatur admin")

// Kinds: platform yang bisa dipakai masuk, sesuai urutan tampil.
var Kinds = []string{GitLab, Gitea}

func Name(kind string) string { return map[string]string{Gitea: "Gitea", GitLab: "GitLab"}[kind] }

// App adalah aplikasi OAuth yang didaftarkan admin di satu server.
type App struct {
	BaseURL  string `json:"base_url"`
	ClientID string `json:"client_id"`
	Secret   string `json:"secret,omitempty"`
}

// oauth adalah alamat dan izin yang berbeda antar platform.
type oauth struct{ authorize, token, scope string }

// Repo di platform asalnya.
type Repo struct {
	ID      int64  `json:"id"`
	Name    string `json:"full_name"`
	Private bool   `json:"private"`
}

func appKey(kind string) string { return "forge.app." + kind }

// App mengembalikan ErrNoApp bila belum diatur.
func (m *Manager) App(ctx context.Context, kind string) (App, error) {
	var a App
	if _, ok := platforms[kind]; !ok {
		return a, ErrNoApp
	}
	v, err := m.Store.Setting(ctx, appKey(kind))
	if err != nil {
		return a, err
	}
	if len(v) == 0 {
		return a, ErrNoApp
	}
	b, err := m.Box.Open(v, appKey(kind))
	if err != nil {
		return a, fmt.Errorf("aplikasi %s tidak bisa dibuka (SKY_MASTER_KEY berubah?): %w", Name(kind), err)
	}
	return a, json.Unmarshal(b, &a)
}

// SaveApp menguji aplikasi ke servernya lalu menyimpannya. secret kosong = pakai yang tersimpan.
func (m *Manager) SaveApp(ctx context.Context, kind string, a App) error {
	if _, ok := platforms[kind]; !ok {
		return invalid("platform harus gitea atau gitlab")
	}
	base, err := cleanURL(a.BaseURL)
	if err != nil {
		return err
	}
	a.BaseURL, a.ClientID, a.Secret = base, strings.TrimSpace(a.ClientID), strings.TrimSpace(a.Secret)
	if a.Secret == "" {
		// Secret lama tidak pernah dikirim ke server lain.
		if old, err := m.App(ctx, kind); err == nil && old.BaseURL == a.BaseURL && old.ClientID == a.ClientID {
			a.Secret = old.Secret
		}
	}
	if a.ClientID == "" || a.Secret == "" {
		return invalid("isi Client ID dan Client secret")
	}
	// Code palsu: server yang mengenali aplikasinya menolak code-nya, bukan aplikasinya.
	_, err = m.grant(ctx, kind, a, map[string]string{"grant_type": "authorization_code", "code": "cek-sky-runner", "redirect_uri": "https://cek.invalid"})
	var se *statusError
	switch {
	case err == nil: // code palsu diterima: bukan server OAuth
		return invalid("server itu tidak menjawab seperti %s", Name(kind))
	case !errors.As(err, &se):
		return invalid("server %s tidak bisa dihubungi: %v", Name(kind), err)
	case se.code == "":
		return invalid("server itu tidak menjawab seperti %s", Name(kind))
	case se.code == "invalid_client" || strings.Contains(strings.ToLower(se.msg), "secret"):
		return invalid("%s menolak Client ID atau Client secret", Name(kind))
	}
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	sealed, err := m.Box.Seal(b, appKey(kind))
	if err != nil {
		return err
	}
	return m.Store.PutSettings(ctx, map[string][]byte{appKey(kind): sealed})
}

// RemoveApp mematikan login platform ini. Akun yang sudah terkait tetap ada, tetapi tokennya tidak bisa diperbarui lagi.
func (m *Manager) RemoveApp(ctx context.Context, kind string) error {
	if _, ok := platforms[kind]; !ok {
		return store.ErrNotFound
	}
	return m.Store.PutSettings(ctx, map[string][]byte{appKey(kind): {}})
}

// AuthorizeURL adalah halaman persetujuan di server platform.
func (m *Manager) AuthorizeURL(ctx context.Context, kind, redirect, state string) (string, error) {
	a, err := m.App(ctx, kind)
	if err != nil {
		return "", err
	}
	o := platforms[kind].oauth()
	q := url.Values{"client_id": {a.ClientID}, "redirect_uri": {redirect}, "response_type": {"code"}, "state": {state}, "scope": {o.scope}}
	return a.BaseURL + o.authorize + "?" + q.Encode(), nil
}

type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int64  `json:"expires_in"`
}

func (m *Manager) grant(ctx context.Context, kind string, a App, in map[string]string) (*tokens, error) {
	in["client_id"], in["client_secret"] = a.ClientID, a.Secret
	var t tokens
	if err := (&conn{base: a.BaseURL}).call(ctx, "", http.MethodPost, platforms[kind].oauth().token, in, &t); err != nil {
		return nil, err
	}
	if t.Access == "" {
		return nil, fmt.Errorf("%s tidak memberi token", Name(kind))
	}
	return &t, nil
}

// accountOwner menggantikan nama pemilik di aad: nama akun bisa berubah, nomornya tidak.
func accountOwner(id int64) string { return "#" + strconv.FormatInt(id, 10) }

func (m *Manager) seal(t *tokens, kind, base string, account int64) (access, refresh []byte, exp *time.Time, err error) {
	if access, err = m.Box.Seal([]byte(t.Access), aad("token", kind, base, accountOwner(account))); err != nil {
		return
	}
	if refresh, err = m.Box.Seal([]byte(t.Refresh), aad("refresh", kind, base, accountOwner(account))); err != nil {
		return
	}
	if t.Expires > 0 {
		at := time.Now().Add(time.Duration(t.Expires) * time.Second)
		exp = &at
	}
	return
}

// SignIn menukar code dengan token, lalu menyimpan akunnya. userID 0 = masuk; create = boleh membuat akun baru.
func (m *Manager) SignIn(ctx context.Context, kind, code, redirect string, userID int64, create bool) (uid, id int64, err error) {
	a, err := m.App(ctx, kind)
	if err != nil {
		return 0, 0, err
	}
	t, err := m.grant(ctx, kind, a, map[string]string{"grant_type": "authorization_code", "code": code, "redirect_uri": redirect})
	if err != nil {
		return 0, 0, fmt.Errorf("tukar code: %w", err)
	}
	c := &conn{kind: kind, base: a.BaseURL, token: t.Access}
	account, login, err := platforms[kind].me(ctx, c)
	if err != nil {
		return 0, 0, fmt.Errorf("baca akun: %w", err)
	}
	if account <= 0 || login == "" {
		return 0, 0, errors.New("baca akun: data tidak lengkap")
	}
	f := store.ForgeAccount{Kind: kind, BaseURL: a.BaseURL, Login: login, ExternalID: account}
	if f.Token, f.Refresh, f.Expires, err = m.seal(t, kind, a.BaseURL, account); err != nil {
		return 0, 0, err
	}
	secret := make([]byte, 24)
	_, _ = rand.Read(secret)
	if f.Secret, err = m.Box.Seal([]byte(hex.EncodeToString(secret)), aad("webhook", kind, a.BaseURL, accountOwner(account))); err != nil {
		return 0, 0, err
	}
	return m.Store.LinkForge(ctx, userID, f, create)
}

// refresh memperbarui token yang habis sebelum `before`.
func (m *Manager) refresh(ctx context.Context, id int64, before time.Time) (*store.Forge, error) {
	var refused *store.Forge
	f, err := m.Store.RefreshForge(ctx, id, before, func(f *store.Forge) error {
		a, err := m.App(ctx, f.Kind)
		if err != nil {
			return err
		}
		if a.BaseURL != f.BaseURL {
			return fmt.Errorf("server %s sudah diganti admin", Name(f.Kind))
		}
		old, err := m.Box.Open(f.Refresh, aad("refresh", f.Kind, f.BaseURL, accountOwner(f.ExternalID)))
		if err != nil {
			return err
		}
		t, err := m.grant(ctx, f.Kind, a, map[string]string{"grant_type": "refresh_token", "refresh_token": string(old)})
		if err != nil {
			if isStatus(err, http.StatusBadRequest, http.StatusUnauthorized) {
				refused = f
			}
			return fmt.Errorf("perbarui token: %w", err)
		}
		if t.Refresh == "" {
			t.Refresh = string(old)
		}
		f.Token, f.Refresh, f.Expires, err = m.seal(t, f.Kind, f.BaseURL, f.ExternalID)
		return err
	})
	if refused != nil {
		if err := m.Store.ForgeExpired(ctx, refused); err != nil {
			m.Log.Error("notifikasi sambungan terputus", "forge", id, "err", err)
		}
	}
	return f, err
}

// RefreshDue menjaga token akun yang punya repo aktif, supaya webhook tidak pernah menunggu pembaruan.
func (m *Manager) RefreshDue(ctx context.Context) (n int64, err error) {
	before := time.Now().Add(15 * time.Minute)
	ids, err := m.Store.ForgesToRefresh(ctx, before)
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if _, err := m.refresh(ctx, id, before); err != nil {
			m.Log.Warn("token akun gagal diperbarui", "forge", id, "err", err)
			continue
		}
		n++
	}
	return n, nil
}

// account memuat koneksi milik pengguna; koneksi access token milik admin ditolak.
func (m *Manager) account(ctx context.Context, id int64) (*conn, error) {
	c, err := m.load(ctx, id)
	if err == nil && c.account == 0 {
		return nil, store.ErrNotFound
	}
	return c, err
}

// friendly mengubah galat API platform menjadi kalimat untuk pengguna.
func friendly(kind string, err error) error {
	var se *statusError
	switch {
	case err == nil || errors.Is(err, store.ErrNotFound) || errors.Is(err, store.ErrConflict) || errors.Is(err, store.ErrInvalidValue):
		return err
	case !errors.As(err, &se):
		return invalid("%s tidak bisa dihubungi. Coba lagi sebentar", Name(kind))
	case se.status == http.StatusUnauthorized || se.code != "":
		return invalid("Sambungan ke %s sudah tidak berlaku. Kaitkan lagi di halaman Akun", Name(kind))
	case kind == GitLab && isStatus(err, http.StatusForbidden, http.StatusNotFound):
		return invalid("Anda harus Maintainer atau Owner di project ini")
	case isStatus(err, http.StatusForbidden, http.StatusNotFound):
		return invalid("Anda harus admin di repo ini")
	}
	return invalid("%s menolak: %s", Name(kind), se.Error())
}

// Repos: repo yang bisa diatur pemilik akun, urut nama.
func (m *Manager) Repos(ctx context.Context, id int64) ([]Repo, error) {
	c, err := m.account(ctx, id)
	if err != nil {
		return nil, m.loadErr(ctx, id, err)
	}
	l, err := platforms[c.kind].repos(ctx, c)
	if err != nil {
		m.Log.Warn("ambil repo gagal", "forge", id, "err", err)
		return nil, friendly(c.kind, err)
	}
	sort.Slice(l, func(i, j int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name) })
	return l, nil
}

// loadErr: gagal memperbarui token terlihat sebagai ajakan mengaitkan ulang, bukan galat server.
func (m *Manager) loadErr(ctx context.Context, id int64, err error) error {
	if errors.Is(err, store.ErrNotFound) {
		return err
	}
	m.Log.Warn("koneksi akun tidak bisa dipakai", "forge", id, "err", err)
	f, ferr := m.Store.Forge(ctx, id)
	if ferr != nil {
		return ferr
	}
	return friendly(f.Kind, &statusError{status: http.StatusUnauthorized})
}

// repoSecret berbeda per repo, jadi admin satu repo tidak bisa memalsukan webhook repo lain.
func repoSecret(secret string, repo int64) string {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write([]byte(strconv.FormatInt(repo, 10)))
	return hex.EncodeToString(h.Sum(nil))
}

// Enable memasang webhook di repo dan mengizinkannya memakai runner. base: alamat publik sky-runner.
func (m *Manager) Enable(ctx context.Context, id, repo int64, base string) error {
	c, err := m.account(ctx, id)
	if err != nil {
		return m.loadErr(ctx, id, err)
	}
	p := platforms[c.kind]
	r, err := p.repo(ctx, c, repo)
	if err != nil {
		return friendly(c.kind, err)
	}
	// Dipesan dulu: dua akun yang mengaktifkan repo yang sama tidak boleh sama-sama memasang webhook.
	hook, err := m.Store.AddForgeRepo(ctx, id, repo, c.base, r.Name)
	if err != nil || hook > 0 {
		return err
	}
	hook, err = p.addHook(ctx, c, r, fmt.Sprintf("%s/webhook/%d?repo=%d", strings.TrimRight(base, "/"), id, repo), repoSecret(c.hook, repo))
	if err == nil {
		err = m.Store.SetForgeHook(ctx, id, repo, hook)
	}
	if err != nil {
		m.Log.Warn("pasang webhook gagal", "forge", id, "repo", r.Name, "err", err)
		if err := m.Store.RemoveForgeRepo(context.WithoutCancel(ctx), id, repo); err != nil {
			m.Log.Error("batalkan aktivasi repo", "forge", id, "repo", r.Name, "err", err)
		}
		return friendly(c.kind, err)
	}
	return nil
}

// Disable mematikan repo. Webhook yang gagal dihapus tidak berbahaya: kirimannya dijawab 404.
func (m *Manager) Disable(ctx context.Context, id, repo int64) error {
	r, err := m.Store.ForgeRepo(ctx, id, repo)
	if err != nil {
		return err
	}
	if err := m.Store.RemoveForgeRepo(ctx, id, repo); err != nil {
		return err
	}
	if c, err := m.account(ctx, id); err != nil {
		m.Log.Warn("webhook tertinggal di repo", "forge", id, "repo", r.Name, "err", err)
	} else {
		m.dropHook(ctx, c, r)
	}
	return nil
}

func (m *Manager) dropHook(ctx context.Context, c *conn, r store.ForgeRepo) {
	if r.HookID == 0 {
		return
	}
	if err := platforms[c.kind].deleteHook(ctx, c, Repo{ID: r.ID, Name: r.Name}, r.HookID); err != nil && !isStatus(err, http.StatusNotFound) {
		m.Log.Warn("webhook tertinggal di repo", "forge", c.id, "repo", r.Name, "err", err)
	}
}

// Unlink memutus akun dari pengguna, lalu menghapus webhook yang pernah dipasang.
func (m *Manager) Unlink(ctx context.Context, userID, id int64) error {
	c, cerr := m.account(ctx, id) // dibuka sebelum tokennya dihapus
	repos, err := m.Store.ForgeRepos(ctx, id)
	if err != nil {
		return err
	}
	if err := m.Store.UnlinkForge(ctx, userID, id); err != nil {
		return err
	}
	if cerr != nil {
		return nil
	}
	// shortcut: berurutan dan berhenti saat waktunya habis, pindahkan ke reconciler bila ada akun dengan ratusan repo.
	for _, r := range repos {
		if ctx.Err() != nil {
			break
		}
		m.dropHook(ctx, c, r)
	}
	return nil
}

// confirmRepo mencocokkan isi webhook dengan repo yang secret-nya dipakai menandatangani, lalu mengisi c.repo.
func (m *Manager) confirmRepo(ctx context.Context, c *conn, r store.ForgeRepo, body []byte) (bool, error) {
	var p struct {
		ProjectID int64 `json:"project_id"` // GitLab
		Project   struct {
			Path string `json:"path_with_namespace"`
		} `json:"project"`
		Repository struct { // Gitea
			ID       int64  `json:"id"`
			FullName string `json:"full_name"`
		} `json:"repository"`
	}
	if json.Unmarshal(body, &p) != nil {
		return false, errPayload
	}
	id, name := p.ProjectID, p.Project.Path
	if c.kind == Gitea {
		id, name = p.Repository.ID, p.Repository.FullName
	}
	if id != r.ID || name == "" {
		return false, nil
	}
	if name != r.Name { // berganti nama atau dipindah: percaya ke API, bukan ke payload
		now, err := platforms[c.kind].repo(ctx, c, r.ID)
		if err != nil {
			return false, err
		}
		if now.Name != name {
			return false, nil
		}
		if err := m.Store.RenameForgeRepo(ctx, c.id, r.ID, name); err != nil {
			return false, err
		}
	}
	c.repo = name
	return true, nil
}
