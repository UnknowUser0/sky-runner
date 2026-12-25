package web

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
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
	mux.Handle("GET /api/v1/me/running", c.authedAny(c.running(func(r *http.Request) int64 { return c.user(r).ID })))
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
	// Statistik berjam-jam tidak perlu ikut dihitung ulang tiap job berubah: cukup kedaluwarsa sendiri.
	c.cachedFor(w, r, 30*time.Second, 0, nil, func(ctx context.Context) (any, error) {
		s, err := c.A.Stats(ctx, rng)
		if errors.Is(err, store.ErrInvalidValue) {
			err = fmt.Errorf("%w: rentang harus 24h, 7d, atau 30d", store.ErrInvalidValue)
		}
		return s, err
	})
}

func (c *Console) hostUsage(w http.ResponseWriter, r *http.Request) {
	rng := r.URL.Query().Get("range")
	c.cachedFor(w, r, 10*time.Second, 0, nil, func(ctx context.Context) (any, error) {
		u, err := c.A.HostUsage(ctx, r.PathValue("id"), rng)
		if errors.Is(err, store.ErrInvalidValue) {
			err = fmt.Errorf("%w: rentang harus 1h, 24h, atau 7d", store.ErrInvalidValue)
		}
		return u, err
	})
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
	p, err := c.A.UsersPage(ctx, query(r))
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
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
		Lang  string `json:"lang"` // bahasa email; kosong = Indonesia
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
	link := base + "/dashboard#/invite/" + tok // di fragment: tidak masuk log server dan header Referer
	out := map[string]any{"email": email, "sent": false}
	if c.Mail.Enabled() {
		subj, text, html := inviteMail(link, role, in.Lang)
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

func (c *Console) invitesList(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := timeout(r)
	defer cancel()
	p, err := c.A.InvitesPage(ctx, query(r))
	if err != nil {
		c.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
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
	c.cached(w, r, u.ID, []string{"notifications", "users"}, func(ctx context.Context) (any, error) {
		return c.A.Notifications(ctx, u.ID, u.Role, query(r).Page)
	})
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
		Disabled *bool   `json:"disabled"`
		Role     *string `json:"role"` // "admin": naikkan, "user": turunkan
	}
	if !readJSON(w, r, &in) {
		return
	}
	ctx, cancel := timeout(r)
	defer cancel()
	switch {
	case in.Role != nil:
		me := c.user(r)
		err := c.A.SetUserRole(ctx, id, *in.Role, me.Username)
		if err == nil {
			c.Log.Info("peran pengguna diubah lewat konsol", "user_id", id, "role", *in.Role, "by", me.Username)
		}
		c.userResult(w, err)
	case in.Disabled != nil:
		c.userResult(w, c.A.SetUserDisabled(ctx, id, *in.Disabled))
	default:
		jsonErr(w, http.StatusBadRequest, "isi disabled atau role")
	}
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
	case errors.Is(err, store.ErrProtected):
		jsonErr(w, http.StatusForbidden, err.Error())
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

// --- masuk lewat GitHub, dan kaitkan akun GitHub (setelah login) -------------------------

// pending: siapa yang memulai alur (0 = belum masuk: masuk atau mendaftar) dan ke mana
// kembali (admin ke halaman Akun).
type pending struct {
	user int64
	back string
}

func (c *Console) linkFail(w http.ResponseWriter, r *http.Request, msg, back string) {
	http.Redirect(w, r, "/dashboard?link_error="+url.QueryEscape(msg)+back, http.StatusFound)
}

func (c *Console) secureCookie(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" ||
		strings.HasPrefix(c.PublicURL, "https://") || !isLocal(r.Host)
}

// githubStart mengalihkan ke GitHub dengan state acak yang juga disimpan di cookie.
// Yang sudah login mengaitkan akunnya; yang belum, masuk atau mendaftar.
func (c *Console) githubStart(w http.ResponseWriter, r *http.Request) {
	id, _, ok := c.GH.OAuthCreds()
	base, err := c.baseURL(r)
	if c.OAuth == nil || !ok || err != nil {
		c.linkFail(w, r, "Login GitHub belum diatur admin.", "")
		return
	}
	http.Redirect(w, r, c.OAuth.AuthorizeURL(id, base+"/auth/github/callback", c.oauthBegin(w, r, "github")), http.StatusFound)
}

// oauthBegin mencatat siapa yang memulai alur dan mengembalikan state acaknya, yang juga disimpan di cookie.
func (c *Console) oauthBegin(w http.ResponseWriter, r *http.Request, platform string) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b) // tidak pernah gagal sejak Go 1.24
	state := platform + "." + base64.RawURLEncoding.EncodeToString(b)
	var p pending
	if u := c.user(r); u != nil {
		p.user = u.ID
		if u.Role == "admin" {
			p.back = "#/settings/account"
		}
	}
	c.oauthPending.Store(state, p)
	time.AfterFunc(10*time.Minute, func() { c.oauthPending.Delete(state) })
	// Lax: callback datang dari situs platform (navigasi lintas situs), Strict tidak akan terkirim.
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Value: state, Path: "/auth/" + platform, MaxAge: 600,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: c.secureCookie(r)})
	return state
}

// oauthEnd memeriksa state di callback dan mengembalikan alur yang dimulai oauthBegin. false = jawaban sudah dikirim.
func (c *Console) oauthEnd(w http.ResponseWriter, r *http.Request, platform string) (p pending, ok bool) {
	http.SetCookie(w, &http.Cookie{Name: oauthCookie, Path: "/auth/" + platform, MaxAge: -1})
	ck, err := r.Cookie(oauthCookie)
	state := r.URL.Query().Get("state")
	if err == nil && strings.HasPrefix(state, platform+".") && subtle.ConstantTimeCompare([]byte(ck.Value), []byte(state)) == 1 {
		if v, found := c.oauthPending.LoadAndDelete(state); found {
			return v.(pending), true
		}
	}
	c.linkFail(w, r, "Sesi kedaluwarsa. Coba lagi.", "")
	return p, false
}

func (c *Console) githubCallback(w http.ResponseWriter, r *http.Request) {
	p, ok := c.oauthEnd(w, r, "github")
	if !ok {
		return
	}
	q := r.URL.Query()
	userID, back := p.user, p.back
	if q.Get("error") != "" || q.Get("code") == "" {
		c.linkFail(w, r, "Permintaan ke GitHub dibatalkan.", back)
		return
	}
	id, secret, ok := c.GH.OAuthCreds()
	base, berr := c.baseURL(r)
	if c.OAuth == nil || !ok || berr != nil {
		c.linkFail(w, r, "Login GitHub belum diatur admin.", back)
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
	if userID == 0 {
		u, ok := c.githubSignIn(ctx, w, r, gu)
		if !ok {
			return
		}
		userID = u.ID
	} else if err := c.A.LinkGitHub(ctx, userID, gu.ID, gu.Login, gu.Avatar); err != nil {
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
	c.Cache.Bump() // instalasi dan repo pengguna ini mungkin berubah
	if p.user == 0 {
		// Sesi baru dibuat setelah semuanya berhasil.
		if err := c.newSession(w, r, &store.User{ID: userID}); err != nil {
			c.Log.Error("login github: buat sesi", "err", err)
			c.linkFail(w, r, "Terjadi kesalahan di server.", "")
			return
		}
	}
	c.Log.Info("github dikaitkan", "login", gu.Login, "installations", len(list))
	http.Redirect(w, r, "/dashboard"+back, http.StatusFound)
}

// githubSignIn: akun yang sudah terkait langsung masuk; yang belum dibuat hanya bila
// pendaftaran dibuka admin. false = jawaban sudah dikirim.
func (c *Console) githubSignIn(ctx context.Context, w http.ResponseWriter, r *http.Request, gu *github.GitHubUser) (*store.User, bool) {
	open, err := c.A.OpenSignup(ctx)
	var u *store.User
	if err == nil {
		u, err = c.A.GitHubUser(ctx, gu.ID, gu.Login, gu.Avatar, open)
	}
	msg := ""
	switch {
	case errors.Is(err, store.ErrNotFound):
		msg = "Akun GitHub ini belum terdaftar. Minta undangan ke admin."
	case errors.Is(err, store.ErrDisabled):
		msg = "Akun ini dinonaktifkan admin."
	case err != nil:
		c.Log.Error("login github", "err", err)
		msg = "Terjadi kesalahan di server."
	case u.Role == "admin": // akun GitHub yang dibobol tidak boleh membuka seluruh control plane
		msg = "Akun admin masuk dengan email dan password."
	}
	if msg != "" {
		c.linkFail(w, r, msg, "")
		return nil, false
	}
	return u, true
}

// --- workspace user -----------------------------------------------------------------------

func (c *Console) me(w http.ResponseWriter, r *http.Request) {
	u := c.user(r)
	st := c.GH.Status()
	c.cached(w, r, u.ID, append([]string{"hosts", "users"}, tenantTopics...), func(ctx context.Context) (any, error) {
		t, err := c.A.UserTenants(ctx, u.ID)
		if err != nil {
			return nil, err
		}
		o, err := c.A.Overview(ctx)
		if err != nil {
			return nil, err
		}
		// hosts_ready: ada host yang menerima job baru. Jumlah dan nama host tetap urusan admin.
		out := map[string]any{"user": map[string]any{"github_login": u.GitHubLogin, "logins": u.Logins}, "installations": t, "app_ready": st.Configured, "hosts_ready": o.HostsByStatus["active"] > 0}
		if st.Slug != "" {
			out["install_url"] = c.githubWeb() + "/apps/" + st.Slug + "/installations/new"
		}
		return out, nil
	})
}

func (c *Console) meJobs(w http.ResponseWriter, r *http.Request) {
	id, q := c.user(r).ID, r.URL.Query()
	c.cached(w, r, id, []string{"jobs", "users"}, func(ctx context.Context) (any, error) {
		return c.A.UserJobs(ctx, id, store.JobFilter{Status: q.Get("status"), Repo: q.Get("repo"), Page: query(r).Page})
	})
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
// Admin juga melihat label nonaktif (enabled=false) karena tenant miliknya tetap dilayani.
func (c *Console) meLabels(w http.ResponseWriter, r *http.Request) {
	admin := c.user(r).Role == "admin"
	key := int64(0) // cache bersama untuk user biasa
	if admin {
		key = c.user(r).ID
	}
	c.cached(w, r, key, []string{"labels"}, func(ctx context.Context) (any, error) {
		all, err := c.A.Labels(ctx)
		out := []store.LabelRow{}
		for _, l := range all {
			if l.Enabled || admin {
				out = append(out, l)
			}
		}
		return out, err
	})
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

func (c *Console) reposFail(w http.ResponseWriter, id int64, err error) {
	c.Log.Warn("ambil repo instalasi gagal", "installation", id, "err", err)
	msg := "Tidak bisa membaca repo dari GitHub. Coba lagi sebentar."
	if github.IsStatus(err, http.StatusNotFound) {
		msg = "GitHub App sudah dilepas dari akun ini. Pasang lagi lewat tombol Pasang GitHub App."
	}
	jsonErr(w, http.StatusBadGateway, msg)
}

func sortRepos(l []github.Repo) {
	sort.Slice(l, func(i, j int) bool { return l[i].FullName < l[j].FullName })
}

type repoItem struct {
	ID       int64  `json:"id,omitempty"` // hanya GitLab dan Gitea
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Selected bool   `json:"selected"`
}

// meRepos: satu halaman repo. allowed=1 hanya memuat yang boleh memakai runner.
func (c *Console) meRepos(w http.ResponseWriter, r *http.Request) {
	id, ok := c.owned(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	if c.Forges != nil && store.IsForge(id) {
		c.forgeRepos(ctx, w, r, id)
		return
	}
	mode, sel, err := c.A.TenantRepos(ctx, id)
	if err != nil {
		c.fail(w, err)
		return
	}
	// Daftarnya datang dari GitHub, jadi disimpan semenit: pindah halaman dan mencari tidak memanggil GitHub lagi.
	raw, err := c.Cache.Get(ctx, "repos:"+strconv.FormatInt(id, 10), time.Minute, []string{"github"}, func(ctx context.Context) ([]byte, error) {
		repos, err := c.GH.Repos(ctx, id)
		if err != nil {
			return nil, err
		}
		return json.Marshal(repos)
	})
	var repos []github.Repo
	if err == nil {
		err = json.Unmarshal(raw, &repos)
	}
	if err != nil {
		c.reposFail(w, id, err)
		return
	}
	sortRepos(repos)
	chosen := map[string]bool{}
	for _, s := range sel {
		chosen[s] = true
	}
	q, onlyAllowed := query(r), r.URL.Query().Get("allowed") != ""
	list, selected := []repoItem{}, 0
	for _, rp := range repos {
		it := repoItem{FullName: rp.FullName, Private: rp.Private, Selected: chosen[rp.FullName]}
		if it.Selected {
			selected++
		}
		if onlyAllowed && mode == "selected" && !it.Selected || !strings.Contains(strings.ToLower(it.FullName), strings.ToLower(q.Q)) {
			continue
		}
		list = append(list, it)
	}
	writeJSON(w, http.StatusOK, struct {
		store.Page[repoItem]
		Mode     string `json:"mode"`
		Selected int    `json:"selected"`
	}{store.PageOf(list, q.Page, len(repos)), mode, selected})
}

// meReposPut: browser hanya memegang satu halaman, jadi ia mengirim yang ditambah dan yang dilepas saja.
func (c *Console) meReposPut(w http.ResponseWriter, r *http.Request) {
	id, ok := c.owned(w, r)
	if !ok {
		return
	}
	var in struct {
		Mode   string   `json:"mode"`
		Add    []string `json:"add"`
		Remove []string `json:"remove"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 512<<10)
	if !readJSONLimited(w, r, &in) {
		return
	}
	if store.IsForge(id) { // repo di sana diaktifkan satu per satu, bersama webhook-nya
		jsonErr(w, http.StatusNotFound, "tidak ditemukan")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	repos := []string{}
	if in.Mode == "selected" {
		all, err := c.GH.Repos(ctx, id)
		if err != nil {
			c.reposFail(w, id, err)
			return
		}
		_, cur, err := c.A.TenantRepos(ctx, id)
		if err != nil {
			c.fail(w, err)
			return
		}
		want := map[string]bool{}
		for _, n := range append(cur, in.Add...) {
			want[n] = true
		}
		for _, n := range in.Remove {
			delete(want, n)
		}
		for _, rp := range all {
			if want[rp.FullName] { // hanya repo yang memang diberikan ke instalasi ini
				repos = append(repos, rp.FullName)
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
