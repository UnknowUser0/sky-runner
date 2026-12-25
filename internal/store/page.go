package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// perPage: jumlah baris per halaman semua daftar di konsol.
const perPage = 10

// Page adalah satu halaman daftar. All mengabaikan pencarian dan penyaring; Total tidak.
type Page[T any] struct {
	Items   []T `json:"items"`
	Total   int `json:"total"`
	All     int `json:"all"`
	No      int `json:"page"`
	PerPage int `json:"per_page"`
}

// newPage menjepit nomor halaman ke yang ada: baris bisa berkurang selagi halaman terakhir dibuka.
func newPage[T any](no, total, all int) Page[T] {
	return Page[T]{Items: []T{}, Total: total, All: all, PerPage: perPage, No: min(max(no, 1), max(1, (total+perPage-1)/perPage))}
}

func (p *Page[T]) offset() int { return (p.No - 1) * perPage }

// Query menyaring daftar: Q dicari sebagai potongan teks tanpa membedakan huruf besar.
type Query struct {
	Q    string
	Sort string
	Role string
	Page int
}

const failedSQL = `('failure', 'timed_out', 'startup_failure')`

// jobStatusSQL menyamakan arti penyaring status dengan jobState di UI.
const jobStatusSQL = `CASE $1::text
	WHEN '' THEN true
	WHEN 'running' THEN j.status = 'running'
	WHEN 'queued' THEN j.status = 'queued'
	WHEN 'completed' THEN j.status = 'completed' AND coalesce(j.conclusion, '') NOT IN ('failure', 'timed_out', 'startup_failure', 'cancelled', 'skipped')
	WHEN 'failed' THEN j.status = 'completed' AND j.conclusion IN ` + failedSQL + `
	WHEN 'rejected' THEN j.status = 'rejected'
	ELSE false END`

// jobSearchSQL: nama host dicari lewat VM-nya sekali, bukan per job.
const jobSearchSQL = `($2::text = '' OR strpos(lower(concat_ws(' ', j.id, j.repo_full_name, j.label, concat_ws(', ', nullif(j.workflow_name, ''), nullif(j.job_name, '')))), lower($2)) > 0
	OR j.id IN (SELECT coalesce(v.job_id, r.job_id) FROM hosts h JOIN vms v ON v.host_id = h.id JOIN vm_requests r ON r.id = v.request_id
	            WHERE $2 <> '' AND strpos(lower(h.name), lower($2)) > 0))`

// JobsPage adalah satu halaman job semua tenant. Counts per status mengabaikan pencarian.
type JobsPage struct {
	Page[JobRow]
	Counts map[string]int `json:"counts"`
}

// shortcut: jumlah dihitung dari seluruh tabel jobs, simpan ringkasan per hari bila tabelnya jutaan baris
func (s *Store) JobsPage(ctx context.Context, status string, f Query) (*JobsPage, error) {
	var total, all, running, queued, done, failed, rejected int
	err := s.Pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE `+jobStatusSQL+` AND `+jobSearchSQL+`), count(*),
		  count(*) FILTER (WHERE j.status = 'running'), count(*) FILTER (WHERE j.status = 'queued'),
		  count(*) FILTER (WHERE j.status = 'completed' AND coalesce(j.conclusion, '') NOT IN ('failure', 'timed_out', 'startup_failure', 'cancelled', 'skipped')),
		  count(*) FILTER (WHERE j.status = 'completed' AND j.conclusion IN `+failedSQL+`), count(*) FILTER (WHERE j.status = 'rejected')
		FROM jobs j`, status, f.Q).Scan(&total, &all, &running, &queued, &done, &failed, &rejected)
	if err != nil {
		return nil, err
	}
	p := &JobsPage{newPage[JobRow](f.Page, total, all), map[string]int{"running": running, "queued": queued, "completed": done, "failed": failed, "rejected": rejected}}
	p.Items, err = s.jobs(ctx, jobStatusSQL+` AND `+jobSearchSQL, perPage, p.offset(), status, f.Q)
	return p, err
}

// hostOrder: urutan yang boleh diminta browser.
var hostOrder = map[string]string{
	"load": `coalesce(sum(v.vcpu), 0)::float8 / greatest(h.vcpu_total, 1) DESC, h.name, h.id`,
	"beat": `h.last_heartbeat_at DESC NULLS LAST, h.name, h.id`,
}

func (s *Store) HostsPage(ctx context.Context, f Query) (*Page[HostRow], error) {
	const match = `strpos(lower(h.name), lower($1)) > 0`
	var total, all int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+match+`), count(*) FROM hosts h`, f.Q).Scan(&total, &all); err != nil {
		return nil, err
	}
	order := hostOrder[f.Sort]
	if order == "" {
		order = `h.name, h.id`
	}
	p := newPage[HostRow](f.Page, total, all)
	var err error
	p.Items, err = s.hosts(ctx, match, order+` LIMIT $2 OFFSET $3`, f.Q, perPage, p.offset())
	return &p, err
}

// HostDetail: satu host, job yang VM-nya sedang hidup di sana, dan enam job terakhirnya.
type HostDetail struct {
	Host   HostRow  `json:"host"`
	Active []JobRow `json:"active"`
	Recent []JobRow `json:"recent"`
}

func (s *Store) HostDetail(ctx context.Context, id string) (*HostDetail, error) {
	h, err := s.hosts(ctx, `h.id = $1`, `h.name`, id)
	if err != nil {
		return nil, err
	}
	if len(h) == 0 {
		return nil, ErrNotFound
	}
	d := &HostDetail{Host: h[0]}
	const here = `SELECT coalesce(v.job_id, r.job_id) FROM vms v JOIN vm_requests r ON r.id = v.request_id WHERE v.host_id = $1`
	if d.Active, err = s.jobs(ctx, `j.status IN ('queued', 'running') AND j.id IN (`+here+` AND v.status NOT IN ('destroyed', 'failed'))`, 500, 0, id); err != nil {
		return nil, err
	}
	d.Recent, err = s.jobs(ctx, `j.id IN (`+here+` ORDER BY v.created_at DESC LIMIT 6)`, 6, 0, id)
	return d, err
}

// HostRef menunjuk satu host di pemberitahuan.
type HostRef struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	LastHeartbeat *time.Time `json:"last_heartbeat"`
}

// Fleet meringkas semua host yang belum dicabut, supaya browser tidak perlu mengambil daftarnya.
type Fleet struct {
	Total     int       `json:"total"`
	Up        int       `json:"up"`       // terhubung (aktif atau dikosongkan)
	Open      int       `json:"open"`     // menerima job baru
	NoImage   int       `json:"no_image"` // aktif, tetapi belum punya image siap
	Down      int       `json:"down"`
	Stale     int       `json:"stale"`     // agent bukan versi yang dibawa controller
	VCPU      int       `json:"vcpu"`      // milik host Up
	UsedVCPU  int       `json:"used_vcpu"` // milik host Up
	OpenVCPU  int       `json:"open_vcpu"`
	FreeVCPU  int       `json:"free_vcpu"` // sisa di host Open
	FirstDown *HostRef  `json:"first_down"`
	FirstOld  *HostRef  `json:"first_stale"`
	Top       []HostRow `json:"top"`    // enam: yang terputus dulu, lalu yang paling sibuk
	Images    []string  `json:"images"` // dipilih di sedikitnya satu host
}

// Fleet: agentVersion adalah versi agent yang dibawa controller ini.
// shortcut: membaca semua host lalu diringkas di Go, pindahkan ke SQL bila host mencapai ribuan
func (s *Store) Fleet(ctx context.Context, agentVersion string) (*Fleet, error) {
	hosts, err := s.hosts(ctx, `h.status <> 'revoked'`, `(`+hostStatusSQL("h.")+` = 'unhealthy') DESC, coalesce(sum(v.vcpu), 0)::float8 / greatest(h.vcpu_total, 1) DESC, h.name`)
	if err != nil {
		return nil, err
	}
	return fleetOf(hosts, agentVersion), nil
}

func fleetOf(hosts []HostRow, agentVersion string) *Fleet {
	f := &Fleet{Total: len(hosts), Top: append([]HostRow{}, hosts[:min(6, len(hosts))]...), Images: []string{}}
	seen := map[string]bool{}
	for _, h := range hosts {
		ref := &HostRef{h.ID, h.Name, h.LastHeartbeat}
		ready := false
		for _, i := range h.Images {
			ready = ready || i.Selected && i.Version != ""
			if i.Selected && !seen[i.ID] {
				seen[i.ID] = true
				f.Images = append(f.Images, i.ID)
			}
		}
		if h.Status == "unhealthy" {
			if f.Down++; f.FirstDown == nil {
				f.FirstDown = ref
			}
		} else {
			f.Up++
			f.VCPU += h.VCPU
			f.UsedVCPU += h.UsedVCPU
		}
		if h.Status == "active" && !ready {
			f.NoImage++
		}
		if h.Status == "active" && ready && !h.Upgrading {
			f.Open++
			f.OpenVCPU += h.VCPU
			f.FreeVCPU += max(0, h.VCPU-h.UsedVCPU)
		}
		if agentVersion != "" && h.AgentVersion != "" && h.AgentVersion != agentVersion {
			if f.Stale++; f.FirstOld == nil {
				f.FirstOld = ref
			}
		}
	}
	return f
}

func (s *Store) TenantsPage(ctx context.Context, f Query) (*Page[TenantRow], error) {
	const match = `strpos(lower(t.account_login), lower($1)) > 0`
	var total, all int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+match+`), count(*) FROM tenants t`, f.Q).Scan(&total, &all); err != nil {
		return nil, err
	}
	p := newPage[TenantRow](f.Page, total, all)
	var err error
	// Baris dipilih dulu; pemakaian hanya dihitung untuk halaman ini.
	p.Items, err = s.scanTenants(ctx, `(SELECT * FROM tenants t WHERE `+match+` ORDER BY t.account_login, t.installation_id LIMIT $2 OFFSET $3) t`, f.Q, perPage, p.offset())
	return &p, err
}

func (s *Store) Tenant(ctx context.Context, installation int64) (*TenantRow, error) {
	l, err := s.scanTenants(ctx, `tenants t WHERE t.installation_id = $1`, installation)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrNotFound
	}
	return &l[0], nil
}

// TenantAlerts: tenant yang kuotanya hampir habis lebih dulu, lalu yang ditangguhkan. Items paling banyak satu halaman.
func (s *Store) TenantAlerts(ctx context.Context) (*Page[TenantRow], error) {
	const today = `date_trunc('day', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`
	// Hanya tenant yang bergerak hari ini yang bisa mendekati kuota.
	l, err := s.scanTenants(ctx, `tenants t WHERE t.suspended
		OR EXISTS (SELECT 1 FROM jobs j WHERE j.installation_id = t.installation_id AND j.queued_at >= `+today+`)
		OR EXISTS (SELECT 1 FROM vms v WHERE v.installation_id = t.installation_id AND v.started_at IS NOT NULL AND coalesce(v.stopped_at, 'infinity') >= `+today+`)`)
	if err != nil {
		return nil, err
	}
	var near, off []TenantRow
	for _, t := range l {
		switch {
		case t.Suspended:
			off = append(off, t)
		case t.MaxJobs > 0 && float64(t.JobsToday) >= 0.9*float64(t.MaxJobs), t.MaxMinutes > 0 && t.MinutesToday >= 0.9*float64(t.MaxMinutes):
			near = append(near, t)
		}
	}
	near = append(near, off...)
	p := newPage[TenantRow](1, len(near), len(near))
	p.Items = append(p.Items, near[:min(perPage, len(near))]...)
	return &p, nil
}

// UsersPage: Role "admin" atau "user"; kosong = keduanya.
func (s *Store) UsersPage(ctx context.Context, f Query) (*Page[UserRow], error) {
	const role = `($2::text = '' OR role = $2)`
	const match = role + ` AND strpos(lower(username || ' ' || coalesce(github_login, '') || ' ' || (SELECT coalesce(string_agg(f.owner, ' '), '') FROM user_installations ui JOIN forges f USING (installation_id)
			WHERE ui.user_id = users.id AND f.external_id IS NOT NULL)), lower($1)) > 0`
	var total, all int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+match+`), count(*) FILTER (WHERE `+role+`) FROM users`, f.Q, f.Role).Scan(&total, &all); err != nil {
		return nil, err
	}
	p := newPage[UserRow](f.Page, total, all)
	var err error
	p.Items, err = s.users(ctx, `WHERE `+match+` ORDER BY role, username LIMIT $3 OFFSET $4`, f.Q, f.Role, perPage, p.offset())
	return &p, err
}

func (s *Store) InvitesPage(ctx context.Context, f Query) (*Page[Invite], error) {
	const match = `strpos(lower(email), lower($1)) > 0`
	var total, all int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+match+`), count(*) FROM invites`, f.Q).Scan(&total, &all); err != nil {
		return nil, err
	}
	p := newPage[Invite](f.Page, total, all)
	rows, err := s.Pool.Query(ctx, `SELECT id, email, role, expires_at, created_at FROM invites WHERE `+match+`
		ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`, f.Q, perPage, p.offset())
	if err != nil {
		return nil, err
	}
	p.Items, err = pgx.AppendRows(p.Items, rows, pgx.RowToStructByPos[Invite])
	return &p, err
}

// LiveFilter menyaring papan runner. Group: "owner" atau "repo"; Pick adalah satu nama di kelompok itu.
type LiveFilter struct {
	Group string
	Pick  string
	Q     string
	Page  int
}

type LiveGroup struct {
	Name  string    `json:"name"`
	N     int       `json:"n"`
	Start time.Time `json:"start"` // runner terlama di kelompok ini
}

// LivePage: satu halaman runner hidup, terlama dulu, beserta ringkasan seluruhnya untuk peta blok.
// Groups berisi maxGroups terbanyak; sisanya terlihat dari GroupCount dan All.
type LivePage struct {
	Page[ActiveRunner]
	Hidden     int         `json:"hidden"` // dari repo privat
	Oldest     *time.Time  `json:"oldest"`
	Groups     []LiveGroup `json:"groups"`
	GroupCount int         `json:"group_count"`
}

const maxGroups = 100

// publicLiveSQL menyaring detail repo privat di dalam query, jadi tidak pernah sampai ke lapisan web dan
// tidak bisa ditebak lewat pencarian. Repo "publik" di Gitea dan GitLab bisa saja hanya terbuka di jaringan
// internal, jadi detailnya selalu disembunyikan.
const publicLiveSQL = `
	SELECT t.account_login AS owner, p.hide AS private, v.status, v.created_at, v.started_at,
	  CASE WHEN p.hide THEN 0 ELSE j.id END AS job_id, CASE WHEN p.hide THEN '' ELSE j.repo_full_name END AS repo,
	  CASE WHEN p.hide THEN '' ELSE j.workflow_name END AS workflow, CASE WHEN p.hide THEN '' ELSE j.job_name END AS name,
	  CASE WHEN p.hide THEN '' ELSE v.label END AS label, v.id AS tie
	FROM vms v
	JOIN tenants t ON t.installation_id = v.installation_id
	LEFT JOIN vm_requests r ON r.id = v.request_id
	LEFT JOIN jobs j ON j.id = coalesce(v.job_id, r.job_id)
	CROSS JOIN LATERAL (SELECT coalesce(j.repo_private, true) OR t.provider <> 'github' AS hide) p
	WHERE v.status NOT IN ('destroyed', 'failed') AND $1::bigint = 0`

// jobLiveSQL: job yang berjalan milik user $1, atau semua tenant bila 0. Hanya untuk yang berhak melihat detailnya.
const jobLiveSQL = `
	SELECT t.account_login AS owner, false AS private, j.status, j.queued_at AS created_at, j.started_at, j.id AS job_id,
	  j.repo_full_name AS repo, j.workflow_name AS workflow, j.job_name AS name, j.label, j.id::text AS tie
	FROM jobs j JOIN tenants t ON t.installation_id = j.installation_id
	WHERE j.status = 'running' AND ($1::bigint = 0 OR j.installation_id IN (SELECT installation_id FROM user_installations WHERE user_id = $1))`

// PublicRunners: halaman publik, tanpa login.
func (s *Store) PublicRunners(ctx context.Context, f LiveFilter) (*LivePage, error) {
	f.Group = "owner"
	return s.live(ctx, publicLiveSQL, 0, f)
}

// RunningJobs: job yang sedang berjalan di instalasi milik user, atau di semua tenant bila userID 0.
func (s *Store) RunningJobs(ctx context.Context, userID int64, f LiveFilter) (*LivePage, error) {
	return s.live(ctx, jobLiveSQL, userID, f)
}

func (s *Store) live(ctx context.Context, src string, userID int64, f LiveFilter) (*LivePage, error) {
	group := "owner"
	if f.Group == "repo" {
		group = "repo"
	}
	with := `WITH a AS (SELECT *, coalesce(started_at, created_at) AS start FROM (` + src + `) s) `
	match := `($2::text = '' OR ` + group + ` = $2) AND ($3::text = '' OR strpos(lower(concat_ws(' ', CASE WHEN private THEN owner ELSE repo END,
		concat_ws(', ', nullif(workflow, ''), nullif(name, '')), label)), lower($3)) > 0)`
	p := &LivePage{}
	err := pgx.BeginTxFunc(ctx, s.Pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var total, all int
		if err := tx.QueryRow(ctx, with+`SELECT count(*) FILTER (WHERE `+match+`), count(*), count(*) FILTER (WHERE private), min(start), count(DISTINCT `+group+`) FROM a`,
			userID, f.Pick, f.Q).Scan(&total, &all, &p.Hidden, &p.Oldest, &p.GroupCount); err != nil {
			return err
		}
		p.Page = newPage[ActiveRunner](f.Page, total, all)
		rows, err := tx.Query(ctx, with+`SELECT `+group+`, count(*)::int, min(start) FROM a GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT $2`, userID, maxGroups)
		if err != nil {
			return err
		}
		if p.Groups, err = pgx.AppendRows([]LiveGroup{}, rows, pgx.RowToStructByPos[LiveGroup]); err != nil {
			return err
		}
		rows, err = tx.Query(ctx, with+`SELECT owner, private, status, created_at, started_at, job_id, repo, workflow, name, label
			FROM a WHERE `+match+` ORDER BY start, tie LIMIT $4 OFFSET $5`, userID, f.Pick, f.Q, perPage, p.offset())
		if err != nil {
			return err
		}
		p.Items, err = pgx.AppendRows(p.Items, rows, pgx.RowToStructByPos[ActiveRunner])
		return err
	})
	return p, err
}

// PageOf memotong daftar yang sudah ada di memori (repo dari GitHub).
func PageOf[T any](l []T, no, all int) Page[T] {
	p := newPage[T](no, len(l), all)
	p.Items = append(p.Items, l[p.offset():min(len(l), p.offset()+perPage)]...)
	return p
}
