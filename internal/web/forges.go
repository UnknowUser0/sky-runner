package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/forge"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

func (c *Console) forgeList(w http.ResponseWriter, r *http.Request) {
	base, err := c.baseURL(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.Forges.List(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	for i := range l {
		l[i].WebhookURL = base + "/webhook/" + strconv.FormatInt(l[i].ID, 10)
	}
	apps := []map[string]any{}
	for _, k := range forge.Kinds {
		a, err := c.Forges.App(ctx, k)
		row := map[string]any{"kind": k, "callback_url": base + "/auth/" + k + "/callback", "connected": err == nil, "base_url": a.BaseURL, "client_id": a.ClientID}
		if err != nil && !errors.Is(err, forge.ErrNoApp) {
			c.Log.Error("aplikasi login", "kind", k, "err", err)
		}
		apps = append(apps, row)
	}
	writeJSON(w, http.StatusOK, map[string]any{"forges": l, "apps": apps})
}

// forgeConnect menambah koneksi, atau mengganti token bila server dan pemiliknya sudah terhubung.
func (c *Console) forgeConnect(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind    string `json:"kind"`
		BaseURL string `json:"base_url"`
		Owner   string `json:"owner"`
		Token   string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	id, err := c.Forges.Connect(ctx, in.Kind, in.BaseURL, in.Owner, in.Token)
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("koneksi forge disimpan lewat konsol", "forge", id, "kind", in.Kind, "url", in.BaseURL, "owner", in.Owner, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (c *Console) forgeDisconnect(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.Forges.Disconnect(ctx, id); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("koneksi forge diputus lewat konsol", "forge", id, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- masuk dengan GitLab dan Gitea (ADR-0008) -------------------------------------------

func (c *Console) forgeAppPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL  string `json:"base_url"`
		ClientID string `json:"client_id"`
		Secret   string `json:"client_secret"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	kind := r.PathValue("kind")
	if err := c.Forges.SaveApp(ctx, kind, forge.App{BaseURL: in.BaseURL, ClientID: in.ClientID, Secret: in.Secret}); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("aplikasi login disimpan lewat konsol", "kind", kind, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *Console) forgeAppDelete(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	kind := r.PathValue("kind")
	if err := c.Forges.RemoveApp(ctx, kind); err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("aplikasi login diputus lewat konsol", "kind", kind, "by", c.user(r).ID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// forgeLogins: platform yang bisa dikaitkan, dan yang tombol masuknya ditampilkan (aturannya sama dengan GitHub).
func (c *Console) forgeLogins(ctx context.Context, open bool) (link, signin []string, err error) {
	link, signin = []string{}, []string{}
	if c.Forges == nil {
		return
	}
	for _, k := range forge.Kinds {
		if _, err := c.Forges.App(ctx, k); err != nil {
			continue
		}
		link = append(link, k)
		ok := open
		if !ok {
			if ok, err = c.Forges.Store.HasForgeOnlyUser(ctx, k); err != nil {
				return nil, nil, err
			}
		}
		if ok {
			signin = append(signin, k)
		}
	}
	return link, signin, nil
}

func (c *Console) forgeStart(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if forge.Name(kind) == "" {
		http.NotFound(w, r)
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	base, err := c.baseURL(r)
	if err == nil {
		_, err = c.Forges.App(ctx, kind)
	}
	if err != nil {
		c.linkFail(w, r, "Login "+forge.Name(kind)+" belum diatur admin.", "")
		return
	}
	to, err := c.Forges.AuthorizeURL(ctx, kind, base+"/auth/"+kind+"/callback", c.oauthBegin(w, r, kind))
	if err != nil {
		c.linkFail(w, r, "Terjadi kesalahan di server.", "")
		return
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func (c *Console) forgeCallback(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	name := forge.Name(kind)
	if name == "" {
		http.NotFound(w, r)
		return
	}
	p, ok := c.oauthEnd(w, r, kind)
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Get("error") != "" || q.Get("code") == "" {
		c.linkFail(w, r, "Permintaan ke "+name+" dibatalkan.", p.back)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	open, err := c.A.OpenSignup(ctx)
	var uid, id int64
	var base string
	if err == nil {
		base, err = c.baseURL(r)
	}
	if err == nil {
		uid, id, err = c.Forges.SignIn(ctx, kind, q.Get("code"), base+"/auth/"+kind+"/callback", p.user, open)
	}
	if err == nil && p.user == 0 {
		err = c.newSession(w, r, &store.User{ID: uid})
	}
	msg := ""
	switch {
	case err == nil:
	case errors.Is(err, store.ErrNotFound):
		msg = "Akun " + name + " ini belum terdaftar. Minta undangan ke admin."
	case errors.Is(err, store.ErrDisabled):
		msg = "Akun ini dinonaktifkan admin."
	case errors.Is(err, store.ErrAdminLogin):
		msg = "Akun admin ini punya password. Masuk dengan email dan password."
	case errors.Is(err, store.ErrConflict):
		msg = strings.TrimPrefix(err.Error(), store.ErrConflict.Error()+": ")
	default:
		c.Log.Warn("masuk dengan forge gagal", "kind", kind, "err", err)
		msg = name + " menolak permintaan. Coba lagi."
	}
	if msg != "" {
		c.linkFail(w, r, msg, p.back)
		return
	}
	c.Cache.Bump() // akun terkait dan reponya berubah
	c.Log.Info("akun forge dikaitkan", "kind", kind, "forge", id, "user", uid)
	back := p.back
	if back == "" {
		back = "#/repos/" + strconv.FormatInt(id, 10) // langkah berikutnya: mengaktifkan repo
	}
	http.Redirect(w, r, "/dashboard"+back, http.StatusFound)
}

// forgeRepos menjawab meRepos untuk akun GitLab dan Gitea.
func (c *Console) forgeRepos(ctx context.Context, w http.ResponseWriter, r *http.Request, id int64) {
	raw, err := c.Cache.Get(ctx, "repos:"+strconv.FormatInt(id, 10), time.Minute, []string{"github"}, func(ctx context.Context) ([]byte, error) {
		l, err := c.Forges.Repos(ctx, id)
		if err != nil {
			return nil, err
		}
		return json.Marshal(l)
	})
	var all []forge.Repo
	if err == nil {
		err = json.Unmarshal(raw, &all)
	}
	var on []store.ForgeRepo
	if err == nil {
		on, err = c.Forges.Store.ForgeRepos(ctx, id)
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	active := map[int64]string{}
	for _, e := range on {
		active[e.ID] = e.Name
	}
	items := []repoItem{}
	for _, e := range all {
		_, sel := active[e.ID]
		delete(active, e.ID)
		items = append(items, repoItem{ID: e.ID, FullName: e.Name, Private: e.Private, Selected: sel})
	}
	// Repo aktif yang aksesnya sudah hilang tetap tampil supaya bisa dimatikan.
	for rid, name := range active {
		items = append([]repoItem{{ID: rid, FullName: name, Private: true, Selected: true}}, items...)
	}
	q, onlyAllowed := query(r), r.URL.Query().Get("allowed") != ""
	list := []repoItem{}
	for _, it := range items {
		if (it.Selected || !onlyAllowed) && strings.Contains(strings.ToLower(it.FullName), strings.ToLower(q.Q)) {
			list = append(list, it)
		}
	}
	writeJSON(w, http.StatusOK, struct {
		store.Page[repoItem]
		Mode     string `json:"mode"`
		Selected int    `json:"selected"`
	}{store.PageOf(list, q.Page, len(items)), "selected", len(on)})
}

// meForgeRepo mengaktifkan (memasang webhook) atau mematikan satu repo.
func (c *Console) meForgeRepo(on bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := c.owned(w, r)
		if !ok {
			return
		}
		repo, err := strconv.ParseInt(r.PathValue("repo"), 10, 64)
		if err != nil || !store.IsForge(id) {
			jsonErr(w, http.StatusNotFound, "tidak ditemukan")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		if on {
			var base string
			if base, err = c.baseURL(r); err == nil {
				err = c.Forges.Enable(ctx, id, repo, base)
			}
		} else {
			err = c.Forges.Disable(ctx, id, repo)
		}
		if err != nil {
			c.fail(w, err)
			return
		}
		c.Log.Info("repo forge diubah user", "forge", id, "repo", repo, "on", on)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

// meForgeUnlink memutus akun GitLab atau Gitea milik user ini.
func (c *Console) meForgeUnlink(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	l, err := c.A.UserTenants(ctx, c.user(r).ID)
	id := int64(0)
	for _, t := range l {
		if store.IsForge(t.InstallationID) && t.Provider == r.PathValue("kind") {
			id = t.InstallationID
		}
	}
	if err == nil {
		err = c.Forges.Unlink(ctx, c.user(r).ID, id)
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("akun forge diputus user", "forge", id)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
