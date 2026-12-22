package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"html"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/github"
	"github.com/UnknowUser0/sky-runner/internal/store"
)

const oauthCookie = "sky_oauth"

// registerWorkspaces memasang route admin tambahan (statistik, limit, user) dan
// route workspace user (/api/v1/me/...).
func (c *Console) registerWorkspaces(mux *http.ServeMux) {
	mux.Handle("GET /api/v1/stats", c.authed(c.stats))
	mux.Handle("GET /api/v1/limits", c.authed(c.limitsGet))
	mux.Handle("PUT /api/v1/limits", c.authed(c.limitsPut))
	mux.Handle("GET /api/v1/users", c.authed(c.usersList))
	mux.Handle("POST /api/v1/users", c.authed(c.userCreate))
	mux.Handle("POST /api/v1/users/invite", c.authed(c.userInvite))
	mux.Handle("GET /api/v1/invites", c.authed(c.invitesList))
	mux.Handle("DELETE /api/v1/invites/{id}", c.authed(c.inviteRevoke))
	mux.Handle("GET /api/v1/labels", c.authed(c.labelsList))
	mux.Handle("POST /api/v1/labels", c.authed(c.labelSave("")))
	mux.Handle("PUT /api/v1/labels/{name}", c.authed(c.labelSave("{name}")))
	mux.Handle("DELETE /api/v1/labels/{name}", c.authed(c.labelDelete))
	mux.Handle("GET /api/v1/notifications", c.authedAny(c.notifications))
	mux.Handle("POST /api/v1/notifications/read", c.authedAny(c.notificationsRead))
	mux.Handle("PATCH /api/v1/users/{id}", c.authed(c.userPatch))
	mux.Handle("DELETE /api/v1/users/{id}", c.authed(c.userDelete))
	mux.Handle("PUT /api/v1/github/oauth", c.authed(c.githubOAuthPut))

	mux.Handle("GET /api/v1/me", c.authedAny(c.me))
	mux.Handle("GET /api/v1/me/jobs", c.authedAny(c.meJobs))
	mux.Handle("GET /api/v1/me/jobs/{id}", c.authedAny(c.meJob))
	mux.Handle("GET /api/v1/me/labels", c.authedAny(c.meLabels))
	mux.Handle("GET /api/v1/me/installations/{id}/repos", c.authedAny(c.meRepos))
	mux.Handle("PUT /api/v1/me/installations/{id}/repos", c.authedAny(c.meReposPut))
}

// --- admin: statistik, limit, user ---------------------------------------------------

func (c *Console) stats(w http.ResponseWriter, r *http.Request) {
	rng := r.URL.Query().Get("range")
	if rng == "" {
		rng = "24h"
	}
	ctx, cancel := timeout(r)
	defer cancel()
	s, err := c.A.Stats(ctx, rng)
	if errors.Is(err, store.ErrInvalidValue) {
		jsonErr(w, http.StatusBadRequest, "rentang harus 24h, 7d, atau 30d")
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s)
}

func (c *Console) limitsGet(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.A.GlobalLimits(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"limits": l, "keys": store.LimitKeys()})
}

func (c *Console) limitsPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Limits store.LimitSet `json:"limits"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.SetGlobalLimits(ctx, in.Limits); err != nil {
		if errors.Is(err, store.ErrInvalidValue) {
			jsonErr(w, http.StatusBadRequest, err.Error())
			return
		}
		c.fail(w, err)
		return
	}
	c.Log.Info("limit global diubah lewat konsol")
	c.limitsGet(w, r)
}

func (c *Console) usersList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	u, err := c.A.ListUsers(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func roleOrUser(r string) (string, bool) {
	switch r {
	case "", "user":
		return "user", true
	case "admin":
		return "admin", true
	}
	return "", false
}

// userCreate: admin membuat akun langsung dengan email dan password awal.
func (c *Console) userCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	email, ok := normEmail(in.Email)
	role, rok := roleOrUser(in.Role)
	switch {
	case !ok:
		jsonErr(w, http.StatusBadRequest, "isi alamat email yang valid")
		return
	case !rok:
		jsonErr(w, http.StatusBadRequest, "role harus admin atau user")
		return
	}
	if p := PasswordProblem(in.Password); p != "" {
		jsonErr(w, http.StatusBadRequest, p)
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		c.fail(w, err)
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	u, err := c.A.CreateUser(ctx, email, hash, role)
	if errors.Is(err, store.ErrConflict) {
		jsonErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("akun dibuat lewat konsol", "id", u.ID, "role", role)
	writeJSON(w, http.StatusCreated, u)
}

// userInvite: admin mengundang lewat email. Bila SMTP tidak aktif atau gagal, tautan
// dikembalikan supaya admin bisa mengirimnya sendiri.
func (c *Console) userInvite(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	email, ok := normEmail(in.Email)
	role, rok := roleOrUser(in.Role)
	if !ok || !rok {
		jsonErr(w, http.StatusBadRequest, "isi alamat email yang valid dan role admin atau user")
		return
	}
	base, err := c.baseURL(r)
	if err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	tok, err := c.A.CreateInvite(ctx, email, role, c.user(r).ID)
	if errors.Is(err, store.ErrConflict) {
		jsonErr(w, http.StatusConflict, err.Error())
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	link := base + "/#/invite/" + tok // di fragment: tidak masuk log server dan header Referer
	out := map[string]any{"email": email, "sent": false}
	if c.Mail.Enabled() {
		subj, text, html := inviteMail(link, role)
		if err := c.Mail.Send(ctx, email, subj, text, html); err != nil {
			c.Log.Warn("email undangan gagal dikirim", "err", err)
			out["error"] = "Email tidak terkirim: " + err.Error()
		} else {
			out["sent"] = true
		}
	}
	if out["sent"] != true {
		out["link"] = link
	}
	c.Log.Info("undangan dibuat", "role", role, "sent", out["sent"])
	writeJSON(w, http.StatusCreated, out)
}

func inviteMail(link, role string) (subject, text, htmlBody string) {
	as := "pengguna"
	if role == "admin" {
		as = "admin"
	}
	subject = "Undangan masuk ke sky-runner"
	text = "Anda diundang menjadi " + as + " di sky-runner.\n\nBuka tautan ini untuk membuat password dan akun Anda (berlaku 7 hari):\n" + link + "\n\nAbaikan email ini bila Anda tidak merasa diundang."
	htmlBody = `<div style="font-family:system-ui,sans-serif;max-width:480px;margin:0 auto;padding:24px;color:#1a1a1a">` +
		`<h2 style="margin:0 0 12px">Undangan ke sky-runner</h2>` +
		`<p>Anda diundang menjadi <b>` + as + `</b>. Buat password untuk menyelesaikan akun Anda.</p>` +
		`<p style="margin:24px 0"><a href="` + html.EscapeString(link) + `" style="background:#4f46e5;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none;font-weight:600;display:inline-block">Buat akun</a></p>` +
		`<p style="color:#666;font-size:13px">Tautan berlaku 7 hari. Abaikan email ini bila Anda tidak merasa diundang.</p></div>`
	return
}

func (c *Console) invitesList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.A.ListInvites(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

func (c *Console) inviteRevoke(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	c.userResult(w, c.A.RevokeInvite(ctx, id))
}

const inviteBad = "Undangan tidak berlaku atau sudah kedaluwarsa. Minta admin mengirim ulang."

func (c *Console) inviteLookup(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	email, err := c.A.InviteEmail(ctx, in.Token)
	if errors.Is(err, store.ErrNotFound) {
		jsonErr(w, http.StatusNotFound, inviteBad)
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"email": email})
}

// inviteAccept membuat akun dari undangan dan langsung masuk.
func (c *Console) inviteAccept(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if p := PasswordProblem(in.Password); p != "" {
		jsonErr(w, http.StatusBadRequest, p)
		return
	}
	hash, err := HashPassword(in.Password)
	if err != nil {
		c.fail(w, err)
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	u, err := c.A.AcceptInvite(ctx, in.Token, hash)
	if errors.Is(err, store.ErrNotFound) {
		jsonErr(w, http.StatusNotFound, inviteBad)
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("undangan diterima", "id", u.ID, "role", u.Role)
	c.startSession(w, r, u)
}

func (c *Console) labelsList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	l, err := c.A.Labels(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, l)
}

// labelResult memetakan galat store ke status HTTP, lalu memuat ulang label webhook bila berhasil.
func (c *Console) labelResult(ctx context.Context, w http.ResponseWriter, err error, ok int) {
	switch {
	case errors.Is(err, store.ErrInvalidValue):
		jsonErr(w, http.StatusBadRequest, strings.TrimPrefix(err.Error(), store.ErrInvalidValue.Error()+": "))
	case errors.Is(err, store.ErrConflict):
		jsonErr(w, http.StatusConflict, strings.TrimPrefix(err.Error(), store.ErrConflict.Error()+": "))
	case err != nil:
		c.fail(w, err)
	default:
		if c.Labels != nil {
			if set, e := c.A.LabelSet(ctx); e == nil {
				c.Labels.Set(set)
			}
		}
		writeJSON(w, ok, map[string]bool{"ok": true})
	}
}

// labelSave: POST membuat label baru; PUT /labels/{name} mengubah ukuran dan/atau namanya.
func (c *Console) labelSave(pathName string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in := store.LabelRow{Enabled: true} // tanpa field enabled: baru = aktif, ubah = tetap seperti sebelumnya
		if pathName != "" {
			ctx, cancel := timeout(r)
			cur, err := c.A.Labels(ctx)
			cancel()
			if err != nil {
				c.fail(w, err)
				return
			}
			for _, l := range cur {
				if l.Name == r.PathValue("name") {
					in.Enabled = l.Enabled
				}
			}
		}
		if !readJSON(w, r, &in) {
			return
		}
		in.Name = strings.ToLower(strings.TrimSpace(in.Name))
		ctx, cancel := timeout(r)
		defer cancel()
		if pathName == "" {
			c.labelResult(ctx, w, c.A.CreateLabel(ctx, in), http.StatusCreated)
			return
		}
		old := r.PathValue("name")
		if in.Name == "" {
			in.Name = old
		}
		c.labelResult(ctx, w, c.A.UpdateLabel(ctx, old, in), http.StatusOK)
	}
}

func (c *Console) labelDelete(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	c.labelResult(ctx, w, c.A.DeleteLabel(ctx, r.PathValue("name")), http.StatusOK)
}

func (c *Console) notifications(w http.ResponseWriter, r *http.Request) {
	u := c.user(r)
	ctx, cancel := timeout(r)
	defer cancel()
	list, unread, err := c.A.Notifications(ctx, u.ID, u.Role)
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": list, "unread": unread})
}

func (c *Console) notificationsRead(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.A.MarkNotificationsRead(ctx, c.user(r).ID); err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (c *Console) userID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return 0, false
	}
	if me := c.user(r); me != nil && me.ID == id {
		jsonErr(w, http.StatusConflict, "tidak bisa mengubah akun yang sedang dipakai")
		return 0, false
	}
	return id, true
}

func (c *Console) userPatch(w http.ResponseWriter, r *http.Request) {
	id, ok := c.userID(w, r)
	if !ok {
		return
	}
	var in struct {
		Disabled *bool `json:"disabled"`
	}
	if !readJSON(w, r, &in) || in.Disabled == nil {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	c.userResult(w, c.A.SetUserDisabled(ctx, id, *in.Disabled))
}

func (c *Console) userDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := c.userID(w, r)
	if !ok {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	c.userResult(w, c.A.DeleteUser(ctx, id))
}

func (c *Console) userResult(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrConflict):
		jsonErr(w, http.StatusConflict, err.Error())
	case err != nil:
		c.fail(w, err)
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func (c *Console) githubOAuthPut(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	if err := c.GH.ConnectOAuth(ctx, in.ClientID, in.ClientSecret); err != nil {
		jsonErr(w, http.StatusBadRequest, err.Error())
		return
	}
	c.Log.Info("kredensial login github disimpan lewat konsol")
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- kaitkan akun GitHub (setelah login) -----------------------------------------------

// pending: siapa yang memulai alur dan ke mana kembali (admin ke halaman Akun).
type pending struct {
	user int64
	back string
}

func (c *Console) linkFail(w http.ResponseWriter, r *http.Request, msg, back string) {
	http.Redirect(w, r, "/?github_error="+url.QueryEscape(msg)+back, http.StatusFound)
}

func (c *Console) secureCookie(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" ||
		strings.HasPrefix(c.PublicURL, "https://") || !isLocal(r.Host)
}

// githubStart mengalihkan ke GitHub dengan state acak yang juga disimpan di cookie.
// Hanya untuk user yang sudah login.
func (c *Console) githubStart(w http.ResponseWriter, r *http.Request) {
	u := c.user(r)
	if u == nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	id, _, ok := c.GH.OAuthCreds()
	base, err := c.baseURL(r)
	if c.OAuth == nil || !ok || err != nil {
		c.linkFail(w, r, "Pengaitan GitHub belum diatur admin.", "")
		return
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		c.linkFail(w, r, "Gagal membuat state.", "")
		return
	}
	state := base64.RawURLEncoding.EncodeToString(b)
	back := ""
	if u.Role == "admin" {
		back = "#/settings/account"
	}
	c.oauthPending.Store(state, pending{u.ID, back})
	time.AfterFunc(10*time.Minute, func() { c.oauthPending.Delete(state) })
	// Lax: callback datang dari github.com (navigasi lintas situs), Strict tidak akan terkirim.
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: state, Path: "/auth/github", MaxAge: 600,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.secureCookie(r)})
	http.Redirect(w, r, c.OAuth.AuthorizeURL(id, base+"/auth/github/callback", state), http.StatusFound)
}

func (c *Console) githubCallback(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Path: "/auth/github", MaxAge: -1})
	ck, err := r.Cookie(oauthCookie)
	q := r.URL.Query()
	if err != nil || q.Get("state") == "" || subtle.ConstantTimeCompare([]byte(ck.Value), []byte(q.Get("state"))) != 1 {
		c.linkFail(w, r, "Sesi kedaluwarsa. Coba lagi.", "")
		return
	}
	uid, found := c.oauthPending.LoadAndDelete(q.Get("state"))
	if !found {
		c.linkFail(w, r, "Sesi kedaluwarsa. Coba lagi.", "")
		return
	}
	p := uid.(pending)
	userID, back := p.user, p.back
	if q.Get("error") != "" || q.Get("code") == "" {
		c.linkFail(w, r, "Pengaitan GitHub dibatalkan.", back)
		return
	}
	id, secret, ok := c.GH.OAuthCreds()
	base, berr := c.baseURL(r)
	if c.OAuth == nil || !ok || berr != nil {
		c.linkFail(w, r, "Pengaitan GitHub belum diatur admin.", back)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	tok, err := c.OAuth.Exchange(ctx, id, secret, q.Get("code"), base+"/auth/github/callback")
	if err != nil {
		c.Log.Warn("kaitkan github: tukar code gagal", "err", err)
		c.linkFail(w, r, "GitHub menolak permintaan. Coba lagi.", back)
		return
	}
	gu, err := c.OAuth.User(ctx, tok)
	if err != nil {
		c.Log.Warn("kaitkan github: ambil user gagal", "err", err)
		c.linkFail(w, r, "Gagal membaca akun GitHub.", back)
		return
	}
	insts, err := c.OAuth.Installations(ctx, tok)
	if err != nil {
		c.Log.Warn("kaitkan github: ambil instalasi gagal", "err", err)
		c.linkFail(w, r, "Gagal membaca instalasi GitHub App.", back)
		return
	}
	if err := c.A.LinkGitHub(ctx, userID, gu.ID, gu.Login, gu.Avatar); err != nil {
		if errors.Is(err, store.ErrConflict) {
			c.linkFail(w, r, "Akun GitHub ini sudah dikaitkan ke pengguna lain.", back)
			return
		}
		c.Log.Error("kaitkan github: simpan", "err", err)
		c.linkFail(w, r, "Terjadi kesalahan di server.", back)
		return
	}
	list := make([]store.Install, len(insts))
	for i, in := range insts {
		list[i] = store.Install{ID: in.ID, Login: in.Login, Type: in.Type}
	}
	if err := c.A.SyncUserInstallations(ctx, userID, list); err != nil {
		c.Log.Error("kaitkan github: sinkron instalasi", "err", err)
		c.linkFail(w, r, "Terjadi kesalahan di server.", back)
		return
	}
	c.Log.Info("github dikaitkan", "login", gu.Login, "installations", len(list))
	http.Redirect(w, r, "/"+back, http.StatusFound)
}

// --- workspace user -----------------------------------------------------------------------

func (c *Console) me(w http.ResponseWriter, r *http.Request) {
	u := c.user(r)
	ctx, cancel := timeout(r)
	defer cancel()
	t, err := c.A.UserTenants(ctx, u.ID)
	if err != nil {
		c.fail(w, err)
		return
	}
	o, err := c.A.Overview(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	st := c.GH.Status()
	// hosts_ready: ada host yang menerima job baru. Jumlah dan nama host tetap urusan admin.
	out := map[string]any{"user": u, "installations": t, "app_ready": st.Configured, "hosts_ready": o.HostsByStatus["active"] > 0}
	if st.Slug != "" {
		out["install_url"] = c.githubWeb() + "/apps/" + st.Slug + "/installations/new"
	}
	writeJSON(w, http.StatusOK, out)
}

func (c *Console) meJobs(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	p, err := c.A.UserJobs(ctx, c.user(r).ID, store.JobFilter{Status: q.Get("status"), Repo: q.Get("repo"), Page: page})
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (c *Console) meJob(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	j, vms, err := c.A.JobDetail(ctx, id)
	if err != nil {
		c.fail(w, err)
		return
	}
	ok, err := c.A.UserOwns(ctx, c.user(r).ID, j.InstallationID)
	if err != nil {
		c.fail(w, err)
		return
	}
	if !ok {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan") // jangan bocorkan job milik orang lain
		return
	}
	j.URL = c.jobURL(j)
	writeJSON(w, http.StatusOK, map[string]any{"job": j, "vms": vms})
}

// meLabels: label yang sedang dilayani, supaya user tahu apa yang bisa ditulis di runs-on.
func (c *Console) meLabels(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	all, err := c.A.Labels(ctx)
	if err != nil {
		c.fail(w, err)
		return
	}
	out := []store.LabelRow{}
	for _, l := range all {
		if l.Enabled {
			out = append(out, l)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// owned memastikan instalasi di URL milik user yang login.
func (c *Console) owned(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return 0, false
	}
	ctx, cancel := timeout(r)
	defer cancel()
	ok, err := c.A.UserOwns(ctx, c.user(r).ID, id)
	if err != nil {
		c.fail(w, err)
		return 0, false
	}
	if !ok {
		jsonErr(w, http.StatusNotFound, "tidak ditemukan") // jangan bocorkan instalasi milik orang lain
		return 0, false
	}
	return id, true
}

func (c *Console) githubRepos(ctx context.Context, w http.ResponseWriter, id int64) ([]github.Repo, bool) {
	repos, err := c.GH.Repos(ctx, id)
	if err != nil {
		c.Log.Warn("ambil repo instalasi gagal", "installation", id, "err", err)
		msg := "Tidak bisa membaca repo dari GitHub. Coba lagi sebentar."
		if github.IsStatus(err, http.StatusNotFound) {
			msg = "GitHub App sudah dilepas dari akun ini. Pasang lagi lewat tombol Pasang GitHub App."
		}
		jsonErr(w, http.StatusBadGateway, msg)
		return nil, false
	}
	sort.Slice(repos, func(i, j int) bool { return repos[i].FullName < repos[j].FullName })
	return repos, true
}

func (c *Console) meRepos(w http.ResponseWriter, r *http.Request) {
	id, ok := c.owned(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	mode, sel, err := c.A.TenantRepos(ctx, id)
	if err != nil {
		c.fail(w, err)
		return
	}
	repos, ok := c.githubRepos(ctx, w, id)
	if !ok {
		return
	}
	chosen := map[string]bool{}
	for _, s := range sel {
		chosen[s] = true
	}
	type item struct {
		FullName string `json:"full_name"`
		Private  bool   `json:"private"`
		Selected bool   `json:"selected"`
	}
	list := make([]item, len(repos))
	for i, rp := range repos {
		list[i] = item{rp.FullName, rp.Private, chosen[rp.FullName]}
	}
	writeJSON(w, http.StatusOK, map[string]any{"mode": mode, "repos": list})
}

func (c *Console) meReposPut(w http.ResponseWriter, r *http.Request) {
	id, ok := c.owned(w, r)
	if !ok {
		return
	}
	var in struct {
		Mode  string   `json:"mode"`
		Repos []string `json:"repos"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	if !readJSONLimited(w, r, &in) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	repos := []string{}
	if in.Mode == "selected" {
		all, ok := c.githubRepos(ctx, w, id)
		if !ok {
			return
		}
		have := map[string]bool{}
		for _, rp := range all {
			have[rp.FullName] = true
		}
		for _, name := range in.Repos {
			if have[name] { // hanya repo yang memang diberikan ke instalasi ini
				repos = append(repos, name)
			}
		}
		if len(repos) == 0 {
			jsonErr(w, http.StatusBadRequest, "Pilih minimal satu repo, atau pilih “Semua repo”.")
			return
		}
	}
	err := c.A.SetTenantRepos(ctx, id, in.Mode, repos)
	if errors.Is(err, store.ErrInvalidValue) {
		jsonErr(w, http.StatusBadRequest, "mode harus all atau selected")
		return
	}
	if err != nil {
		c.fail(w, err)
		return
	}
	c.Log.Info("pilihan repo diubah user", "installation", id, "mode", in.Mode, "repos", len(repos))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": in.Mode, "count": len(repos)})
}
