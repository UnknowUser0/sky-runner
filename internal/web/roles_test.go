package web

import (
	"errors"
	"testing"

	"github.com/UnknowUser0/sky-runner/internal/store"
)

// TestUserRoles: admin menaikkan dan menurunkan peran, dan super admin terlindung dari admin
// lain di server, bukan hanya di UI.
func TestUserRoles(t *testing.T) {
	srv, _, st := newConsole(t)
	ctx := t.Context()
	const pw = "Password-Panjang1!"
	login := func(email string) *client {
		c := &client{t: t, srv: srv}
		code, _, ck := c.do("POST", "/api/v1/login", creds{email, pw})
		if code != 200 {
			t.Fatalf("login %s = %d", email, code)
		}
		c.jar = ck
		return c
	}
	sup := &client{t: t, srv: srv}
	_, _, sup.jar = sup.do("POST", "/api/v1/setup", creds{"super@contoh.com", pw})
	for email, role := range map[string]string{"ani@contoh.com": "admin", "budi@contoh.com": "user"} {
		if code, _, _ := sup.do("POST", "/api/v1/users", map[string]any{"email": email, "password": pw, "role": role}); code != 201 {
			t.Fatalf("buat %s = %d", email, code)
		}
	}
	git, err := st.GitHubUser(ctx, 77, "gitonly", "", true)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	users, _ := st.ListUsers(ctx)
	for _, u := range users {
		ids[u.Username] = u.ID
		if u.SuperAdmin != (u.Username == "super@contoh.com") {
			t.Fatalf("super admin harus akun setup saja: %+v", u)
		}
	}
	role := func(c *client, email, role string) int {
		code, _, _ := c.do("PATCH", "/api/v1/users/"+itoa(ids[email]), map[string]any{"role": role})
		return code
	}

	// --- naik jadi admin: hanya akun yang sudah pernah masuk ---
	if code := role(sup, "budi@contoh.com", "admin"); code != 409 {
		t.Fatalf("naikkan akun yang belum pernah masuk = %d, mau 409", code)
	}
	budi := login("budi@contoh.com")
	if code, _, _ := budi.do("GET", "/api/v1/overview", nil); code != 403 {
		t.Fatalf("pengguna membuka API admin = %d, mau 403", code)
	}
	if code := role(sup, "budi@contoh.com", "root"); code != 400 {
		t.Fatalf("peran tak dikenal = %d, mau 400", code)
	}
	if code := role(sup, "budi@contoh.com", "admin"); code != 200 {
		t.Fatalf("naikkan budi = %d", code)
	}
	if code, _, _ := budi.do("GET", "/api/v1/overview", nil); code != 200 {
		t.Fatalf("budi setelah jadi admin = %d, mau 200", code)
	}
	// Akun tanpa password tetap masuk lewat GitHub setelah jadi admin; yang punya password tidak.
	ids["git"] = git.ID
	if code := role(sup, "git", "admin"); code != 200 {
		t.Fatalf("akun yang hanya masuk lewat GitHub dijadikan admin = %d", code)
	}
	if u, err := st.GitHubUser(ctx, 77, "gitonly", "", false); err != nil || u.Role != "admin" {
		t.Fatalf("admin tanpa password masuk lewat GitHub = %+v %v", u, err)
	}
	if ok, err := st.HasGitHubOnlyUser(ctx); err != nil || !ok {
		t.Fatalf("tombol masuk GitHub hilang untuk admin tanpa password: %v", err)
	}
	if code := role(sup, "git", "user"); code != 200 {
		t.Fatalf("turunkan admin GitHub = %d", code)
	}
	if err := st.LinkGitHub(ctx, ids["ani@contoh.com"], 78, "ani", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GitHubUser(ctx, 78, "ani", "", false); !errors.Is(err, store.ErrAdminLogin) {
		t.Fatalf("admin dengan password masuk lewat GitHub = %v", err)
	}
	if code, _, _ := sup.do("PATCH", "/api/v1/users/"+itoa(ids["budi@contoh.com"]), map[string]any{}); code != 400 {
		t.Fatalf("PATCH tanpa isi = %d, mau 400", code)
	}

	// --- super admin: admin biasa ditolak di setiap jalur, juga lewat store ---
	ani := login("ani@contoh.com")
	superID := itoa(ids["super@contoh.com"])
	for _, r := range []struct {
		method string
		body   map[string]any
	}{{"PATCH", map[string]any{"role": "user"}}, {"PATCH", map[string]any{"disabled": true}}, {"DELETE", nil}} {
		if code, _, _ := ani.do(r.method, "/api/v1/users/"+superID, r.body); code != 403 {
			t.Fatalf("admin biasa %s super admin %v = %d, mau 403", r.method, r.body, code)
		}
	}
	if err := st.SetUserRole(ctx, ids["super@contoh.com"], "user", "x"); !errors.Is(err, store.ErrProtected) {
		t.Fatalf("store menurunkan super admin = %v", err)
	}
	if code := role(sup, "super@contoh.com", "user"); code != 409 {
		t.Fatalf("mengubah akun sendiri = %d, mau 409", code)
	}

	// --- turun jadi pengguna: sesi admin orang itu langsung dicabut ---
	if code := role(ani, "budi@contoh.com", "user"); code != 200 {
		t.Fatalf("admin biasa menurunkan admin lain = %d", code)
	}
	if code, _, _ := budi.do("GET", "/api/v1/me", nil); code != 401 {
		t.Fatalf("sesi budi setelah diturunkan = %d, mau 401", code)
	}
	var n int
	if err := st.Pool.QueryRow(ctx, `SELECT count(*)::int FROM notifications WHERE kind = 'role_changed'`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("notifikasi perubahan peran = %d %v, mau 4", n, err)
	}

	// --- pindah super admin hanya dari server (CLI) ---
	if err := st.SetSuperAdmin(ctx, "budi@contoh.com"); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("super admin ke pengguna biasa = %v", err)
	}
	if err := st.SetSuperAdmin(ctx, "ani@contoh.com"); err != nil {
		t.Fatal(err)
	}
	if code := role(sup, "ani@contoh.com", "user"); code != 403 {
		t.Fatalf("admin lama menurunkan super admin baru = %d, mau 403", code)
	}
	if code := role(ani, "super@contoh.com", "user"); code != 200 {
		t.Fatalf("super admin lama kini bisa diturunkan = %d", code)
	}
	var page store.Page[store.UserRow]
	getList(t, ani, "/api/v1/users?role=admin", &page)
	if len(page.Items) != 1 || !page.Items[0].SuperAdmin || !page.Items[0].HasPassword || page.Items[0].Username != "ani@contoh.com" {
		t.Fatalf("daftar admin = %+v", page.Items)
	}
}
