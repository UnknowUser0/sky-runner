package store

import (
	"context"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/jackc/pgx/v5"
)

// PoolCapacity adalah gabungan semua host yang sedang menerima job. Halamannya publik, tanpa login: jumlah,
// keadaan, dan beban tiap host boleh terlihat, tetapi nama dan id-nya tidak.
type PoolCapacity struct {
	Total   hoststats.Res `json:"total"`
	Used    hoststats.Res `json:"used"`
	Running int           `json:"running"` // VM hidup
	Queued  int           `json:"queued"`  // permintaan yang menunggu tempat
	Servers []PublicHost  `json:"servers"` // menurut urutan pendaftaran
}

type PublicHost struct {
	Status        string `json:"status"` // running, idle, down
	VMs           int    `json:"vms"`
	VCPU          int    `json:"vcpu"`
	UsedVCPU      int    `json:"used_vcpu"`
	MemoryMiB     int    `json:"memory_mib"`
	UsedMemoryMiB int    `json:"used_memory_mib"`
}

func (s *Store) Capacity(ctx context.Context) (*PoolCapacity, error) {
	var c PoolCapacity
	err := s.Pool.QueryRow(ctx, `
		WITH h AS (SELECT * FROM hosts WHERE `+hostStatusSQL("")+` = 'active' AND upgrade_requested_at IS NULL),
		v AS (SELECT * FROM machines WHERE status NOT IN ('destroyed', 'failed') AND host_id IN (SELECT id FROM h))
		SELECT (SELECT coalesce(sum(vcpu_total), 0)::int FROM h), (SELECT coalesce(sum(memory_mib_total), 0)::int FROM h),
		  (SELECT coalesce(sum(disk_gib_total), 0)::int FROM h),
		  (SELECT coalesce(sum(vcpu), 0)::int FROM v), (SELECT coalesce(sum(memory_mib), 0)::int FROM v),
		  (SELECT coalesce(sum(disk_gib), 0)::int FROM v), (SELECT count(*)::int FROM v WHERE status <> 'sleeping'),
		  (SELECT count(*)::int FROM vm_requests WHERE status = 'pending')`).
		Scan(&c.Total.VCPU, &c.Total.MemoryMiB, &c.Total.DiskGiB, &c.Used.VCPU, &c.Used.MemoryMiB, &c.Used.DiskGiB, &c.Running, &c.Queued)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT CASE WHEN `+hostStatusSQL("h.")+` = 'unhealthy' THEN 'down' WHEN v.n > 0 THEN 'running' ELSE 'idle' END,
		  v.n, h.vcpu_total, v.vcpu, h.memory_mib_total, v.mem
		FROM hosts h, LATERAL (SELECT count(*) FILTER (WHERE m.status <> 'sleeping')::int AS n, coalesce(sum(m.vcpu), 0)::int AS vcpu,
		  coalesce(sum(m.memory_mib), 0)::int AS mem FROM machines m WHERE m.host_id = h.id AND m.status NOT IN ('destroyed', 'failed')) v
		WHERE h.status <> 'revoked' ORDER BY h.created_at, h.id`)
	if err != nil {
		return nil, err
	}
	c.Servers, err = pgx.CollectRows(rows, pgx.RowToStructByPos[PublicHost])
	return &c, err
}

// ActiveRunner adalah runner hidup untuk halaman publik, tanpa login. Pada repo privat
// hanya Owner, Status, dan waktunya yang terisi.
type ActiveRunner struct {
	Owner     string     `json:"owner"`
	Private   bool       `json:"private"`
	Status    string     `json:"status"`
	CreatedAt time.Time  `json:"created_at"`
	StartedAt *time.Time `json:"started_at"`
	JobID     int64      `json:"job_id,omitempty"`
	Repo      string     `json:"repo,omitempty"`
	Workflow  string     `json:"workflow,omitempty"`
	Name      string     `json:"name,omitempty"`
	Label     string     `json:"label,omitempty"`
}

// PrivateAccess: hubungan user dengan instalasi pemilik repo privat.
type PrivateAccess struct {
	Owner    bool // akun pribadi milik user sendiri, atau akun GitLab/Gitea yang ia kaitkan
	Member   bool // organisasi; akses per repo masih harus dicek ke GitHub
	Login    string
	GitHubID int64
}

func (s *Store) PrivateAccess(ctx context.Context, userID, installation int64) (PrivateAccess, error) {
	var a PrivateAccess
	err := s.Pool.QueryRow(ctx, `
		SELECT coalesce(u.github_login, ''), coalesce(u.github_id, 0),
		  t.provider <> 'github' OR (t.account_type = 'User' AND lower(t.account_login) = lower(u.github_login)),
		  t.provider = 'github' AND t.account_type = 'Organization'
		FROM user_installations ui JOIN users u ON u.id = ui.user_id JOIN tenants t ON t.installation_id = ui.installation_id
		WHERE ui.user_id = $1 AND ui.installation_id = $2 AND (u.github_login IS NOT NULL OR t.provider <> 'github')`, userID, installation).
		Scan(&a.Login, &a.GitHubID, &a.Owner, &a.Member)
	if err == pgx.ErrNoRows {
		return PrivateAccess{}, nil
	}
	return a, err
}
