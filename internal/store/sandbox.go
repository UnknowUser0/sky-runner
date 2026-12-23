package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/UnknowUser0/sky-runner/internal/images"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Alasan sandbox tidak bisa dibuat. Teksnya ditampilkan apa adanya di konsol.
var (
	ErrSandboxOff   = errors.New("Sandbox belum diaktifkan admin.")
	ErrSandboxQuota = errors.New("Jatah sandbox sedang terpakai semua. Coba ukuran lebih kecil atau tunggu sandbox lain selesai.")
	ErrSandboxBusy  = errors.New("Host sedang penuh oleh job. Coba lagi beberapa menit lagi.")
	ErrSandboxLimit = errors.New("Batas jumlah sandbox Anda sudah tercapai. Hapus yang lama dulu.")
	ErrSandboxHost  = errors.New("Belum ada host yang mendukung sandbox.")
	ErrSandboxName  = errors.New("Nama ini sudah dipakai sandbox Anda yang lain.")
	ErrSandboxTime  = errors.New("Lama sandbox sudah mencapai batas maksimal.")
	ErrSandboxSize  = errors.New("Ukuran ini baru saja dinonaktifkan atau dihapus admin. Pilih ukuran lain.")
)

const (
	settingSandbox = "sandbox"
	// maxSandboxHours: batas atas lama sandbox, berapa pun setelan admin.
	maxSandboxHours = 24
	// SandboxForever sebagai jumlah jam: tanpa batas waktu, hanya untuk admin.
	SandboxForever = -1
	// foreverMinutes: 100 tahun. Agent (juga versi lama) selalu memasang batas waktu di sisinya.
	foreverMinutes  = 100 * 365 * 24 * 60
	maxSandboxSizes = 20
	// MaxSandboxPorts: port HTTP yang bisa dipublikasikan per sandbox.
	MaxSandboxPorts = 3
	// sandboxClaimWait: agent mengambil sandbox dalam hitungan detik; lewat ini tempatnya dilepas.
	sandboxClaimWait = 60 * time.Second
	sandboxWarn      = 10 * time.Minute
)

var sandboxName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// SandboxSize adalah satu ukuran yang bisa dipilih. Off: hanya admin yang bisa memakainya.
type SandboxSize struct {
	Name string `json:"name"`
	Capacity
	Off bool `json:"off"`
}

// defaultSandboxSizes berlaku sampai admin mengubahnya. Konsol menerjemahkan ketiga nama ini.
func defaultSandboxSizes() []SandboxSize {
	return []SandboxSize{
		{Name: "small", Capacity: Capacity{VCPU: 1, MemoryMiB: 2048, DiskGiB: 10}},
		{Name: "medium", Capacity: Capacity{VCPU: 2, MemoryMiB: 4096, DiskGiB: 20}},
		{Name: "large", Capacity: Capacity{VCPU: 4, MemoryMiB: 8192, DiskGiB: 40}},
	}
}

// SandboxSettings: jatah semua sandbox (batas atas, bukan ruang yang dikunci). Jatah 0 = fitur mati.
type SandboxSettings struct {
	VCPU      int `json:"vcpu"`
	MemoryMiB int `json:"memory_mib"`
	DiskGiB   int `json:"disk_gib"`
	PerUser   int `json:"per_user"`
	MaxHours  int `json:"max_hours"`
	// Sizes: urutannya dipakai di formulir. Hours: pilihan lama, urut naik.
	Sizes []SandboxSize `json:"sizes"`
	Hours []int         `json:"hours"`
}

func (c SandboxSettings) Enabled() bool { return c.VCPU > 0 && c.MemoryMiB > 0 && c.DiskGiB > 0 }

func parseSandboxSettings(b []byte) SandboxSettings {
	c := SandboxSettings{PerUser: 1, MaxHours: maxSandboxHours}
	_ = json.Unmarshal(b, &c)
	return c.withDefaults()
}

// withDefaults melengkapi setelan dari sebelum ukuran dan pilihan lama bisa diatur.
func (c SandboxSettings) withDefaults() SandboxSettings {
	if c.Sizes == nil {
		c.Sizes = defaultSandboxSizes()
	}
	if len(c.Hours) == 0 {
		for _, h := range []int{1, 4, 12, maxSandboxHours} {
			if h < c.MaxHours {
				c.Hours = append(c.Hours, h)
			}
		}
		c.Hours = append(c.Hours, c.MaxHours)
	}
	return c
}

// SizesFor: ukuran yang boleh dipakai. Admin boleh memakai yang nonaktif.
func (c SandboxSettings) SizesFor(admin bool) []SandboxSize {
	return slices.DeleteFunc(slices.Clone(c.Sizes), func(s SandboxSize) bool { return s.Off && !admin })
}

func (c SandboxSettings) valid() bool {
	if min(c.VCPU, c.MemoryMiB, c.DiskGiB) < 0 || max(c.VCPU, c.MemoryMiB, c.DiskGiB) > 1<<30 ||
		c.PerUser < 1 || c.PerUser > 100 || c.MaxHours < 1 || c.MaxHours > maxSandboxHours {
		return false
	}
	names := map[string]bool{}
	for _, s := range c.Sizes {
		key := strings.ToLower(s.Name)
		if s.Name == "" || utf8.RuneCountInString(s.Name) > 24 || names[key] {
			return false
		}
		names[key] = true
		if s.VCPU < 1 || s.VCPU > 32 || s.MemoryMiB < 512 || s.MemoryMiB > 1<<20 || s.DiskGiB < 5 || s.DiskGiB > 1<<16 {
			return false
		}
	}
	return len(c.Sizes) > 0 && len(c.Sizes) <= maxSandboxSizes && len(c.Hours) <= 8 && c.Hours[0] >= 1 && c.Hours[len(c.Hours)-1] <= c.MaxHours
}

func (s *Store) SandboxSettings(ctx context.Context) (SandboxSettings, error) {
	b, err := s.Setting(ctx, settingSandbox)
	return parseSandboxSettings(b), err
}

func (s *Store) SetSandboxSettings(ctx context.Context, c SandboxSettings) error {
	c = c.withDefaults()
	for i := range c.Sizes {
		c.Sizes[i].Name = strings.TrimSpace(c.Sizes[i].Name)
	}
	slices.Sort(c.Hours)
	c.Hours = slices.Compact(c.Hours)
	if !c.valid() {
		return ErrInvalidValue
	}
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return s.PutSettings(ctx, map[string][]byte{settingSandbox: b})
}

// SandboxPort adalah port HTTP yang sedang dipublikasikan.
type SandboxPort struct {
	Port int    `json:"port"`
	URL  string `json:"url"`
}

type Sandbox struct {
	ID        string        `json:"id"`
	Name      string        `json:"name"`
	Image     string        `json:"image"`
	VCPU      int           `json:"vcpu"`
	MemoryMiB int           `json:"memory_mib"`
	DiskGiB   int           `json:"disk_gib"`
	Status    string        `json:"status"`
	Ports     []SandboxPort `json:"ports"`
	CreatedAt time.Time     `json:"created_at"`
	ExpiresAt *time.Time    `json:"expires_at"` // null = tanpa batas
	HostID    string        `json:"-"`
}

const sandboxCols = `s.id, s.name, s.image, s.vcpu, s.memory_mib, s.disk_gib, s.status, s.ports, s.created_at, s.expires_at, s.host_id`

// sandboxAlive: masih memakai jatah sandbox (stopping belum benar-benar hilang dari host).
const sandboxAlive = `s.status IN ('provisioning', 'booting', 'running', 'stopping')`

// sandboxHostSQL: host yang bisa menjalankan sandbox memakai image arsitektur aslinya. Agent dan
// base image sebelum v0.6 belum mengenal sandbox.
var sandboxHostSQL = `h.status = 'active' AND h.upgrade_requested_at IS NULL AND h.last_heartbeat_at > now() - $1::interval
	AND h.agent_version <> '' AND h.agent_version !~ '^v?0\.[0-5]\.'
	AND EXISTS (SELECT 1 FROM jsonb_array_elements(h.image_state) e
	  WHERE e->>'id' = ` + nativeImageSQL + ` AND e->>'version' <> '' AND e->>'version' !~ '^(image-)?v?0\.[0-5]\.')
	AND ` + nativeImageSQL + ` = ANY(h.images)`

const nativeImageSQL = `(CASE WHEN h.info->>'arch' = 'arm64' THEN '` + images.LinuxARM64 + `' ELSE '` + images.LinuxX64 + `' END)`

// lockHost mengunci host lalu menghitung sisa ruangnya. Dua perintah terpisah: hitungan dalam
// satu perintah dengan FOR UPDATE memakai data dari sebelum kunci didapat.
func lockHost(ctx context.Context, tx pgx.Tx, hostID string) (status string, total int, free Capacity, err error) {
	if _, err = tx.Exec(ctx, `SELECT 1 FROM hosts WHERE id = $1 FOR UPDATE`, hostID); err != nil {
		return
	}
	err = tx.QueryRow(ctx, hostFreeSQL+` WHERE h.id = $1`, hostID).Scan(&status, &total, &free.VCPU, &free.MemoryMiB, &free.DiskGiB)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrNotFound
	}
	return
}

func (c Capacity) fits(free Capacity) bool {
	return c.VCPU <= free.VCPU && c.MemoryMiB <= free.MemoryMiB && c.DiskGiB <= free.DiskGiB
}

// CreateSandbox memesan tempat di host yang paling lengang. Tidak ada antrean: bila tidak muat,
// permintaan ditolak dengan alasannya. hours SandboxForever: tanpa batas waktu.
func (s *Store) CreateSandbox(ctx context.Context, userID int64, name, size string, hours int) (*Sandbox, error) {
	if !sandboxName.MatchString(name) || (hours < 1 && hours != SandboxForever) {
		return nil, ErrInvalidValue
	}
	var out *Sandbox
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		// Satu pembuatan pada satu waktu: dua permintaan tidak bisa sama-sama melewati jatah.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7340015)`); err != nil {
			return err
		}
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, settingSandbox).Scan(&raw); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		cfg := parseSandboxSettings(raw)
		if !cfg.Enabled() {
			return ErrSandboxOff
		}
		var admin bool
		if err := tx.QueryRow(ctx, `SELECT role = 'admin' FROM users WHERE id = $1`, userID).Scan(&admin); err != nil {
			return err
		}
		if hours > cfg.MaxHours || (hours == SandboxForever && !admin) {
			return ErrInvalidValue
		}
		sizes := cfg.SizesFor(admin)
		pick := slices.IndexFunc(sizes, func(s SandboxSize) bool { return s.Name == size })
		if pick < 0 {
			return ErrSandboxSize
		}
		need := sizes[pick].Capacity
		var mine int
		var used Capacity
		if err := tx.QueryRow(ctx, `
			SELECT count(*) FILTER (WHERE s.user_id = $1 AND s.status <> 'stopping')::int,
			  coalesce(sum(s.vcpu), 0)::int, coalesce(sum(s.memory_mib), 0)::int, coalesce(sum(s.disk_gib), 0)::int
			FROM sandboxes s WHERE `+sandboxAlive, userID).Scan(&mine, &used.VCPU, &used.MemoryMiB, &used.DiskGiB); err != nil {
			return err
		}
		if mine >= cfg.PerUser {
			return ErrSandboxLimit
		}
		if !need.fits(Capacity{cfg.VCPU - used.VCPU, cfg.MemoryMiB - used.MemoryMiB, cfg.DiskGiB - used.DiskGiB}) {
			return ErrSandboxQuota
		}
		rows, err := tx.Query(ctx, `
			SELECT h.id, `+nativeImageSQL+` FROM hosts h
			LEFT JOIN LATERAL (SELECT sum(m.vcpu) AS vcpu FROM machines m WHERE m.host_id = h.id AND m.status <> 'destroyed') u ON true
			WHERE `+sandboxHostSQL+` ORDER BY coalesce(u.vcpu, 0)::float8 / h.vcpu_total, h.id`, interval(liveWindow))
		if err != nil {
			return err
		}
		type host struct{ ID, Image string }
		hosts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[host])
		if err != nil {
			return err
		}
		if len(hosts) == 0 {
			return ErrSandboxHost
		}
		for _, h := range hosts {
			_, _, free, err := lockHost(ctx, tx, h.ID)
			if err != nil {
				return err
			}
			if !need.fits(free) {
				continue
			}
			if waiting, err := jobWaiting(ctx, tx, h.ID, free); err != nil {
				return err
			} else if waiting {
				continue
			}
			disk, err := pickDisk(ctx, tx, h.ID)
			if err != nil {
				return err
			}
			row, err := tx.Query(ctx, `
				INSERT INTO sandboxes AS s (id, user_id, host_id, name, image, vcpu, memory_mib, disk_gib, expires_at, disk)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $9 > 0 THEN now() + make_interval(hours => $9) END, $10) RETURNING `+sandboxCols,
				newID("sb-"), userID, h.ID, name, h.Image, need.VCPU, need.MemoryMiB, need.DiskGiB, hours, disk)
			if err != nil {
				return err
			}
			b, err := pgx.CollectExactlyOneRow(row, pgx.RowToStructByPos[Sandbox])
			out = &b
			return err
		}
		return ErrSandboxBusy
	})
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return nil, ErrSandboxName
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// jobWaiting: ada job yang muat di sisa ruang host ini dan hanya menunggu giliran. Job yang tertahan
// limit tenant-nya sendiri tidak dihitung, supaya satu tenant tidak memblokir sandbox semua orang.
func jobWaiting(ctx context.Context, tx pgx.Tx, hostID string, free Capacity) (bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT r.installation_id FROM vm_requests r JOIN hosts h ON h.id = $1
		WHERE r.status = 'pending' AND r.admitted AND `+canRunSQL("r.image")+`
		  AND r.vcpu <= $2 AND r.memory_mib <= $3 AND r.disk_gib <= $4`, hostID, free.VCPU, free.MemoryMiB, free.DiskGiB)
	if err != nil {
		return false, err
	}
	insts, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return false, err
	}
	for _, inst := range insts {
		var suspended bool
		var override []byte
		var active int
		if err := tx.QueryRow(ctx, `
			SELECT t.suspended, t.limits,
			  (SELECT count(*) FROM vms v WHERE v.installation_id = t.installation_id AND v.status NOT IN ('destroyed', 'failed'))
			FROM tenants t WHERE t.installation_id = $1`, inst).Scan(&suspended, &override, &active); err != nil {
			return false, err
		}
		eff, err := effectiveLimits(ctx, tx, inst, override)
		if err != nil {
			return false, err
		}
		if maxPar, on := eff.Get("max_parallel"); !suspended && (!on || active < maxPar) {
			return true, nil
		}
	}
	return false, nil
}

// claimSandbox menyerahkan sandbox yang tempatnya sudah dipesan di host ini.
func claimSandbox(ctx context.Context, tx pgx.Tx, hostID string) (*ClaimedVM, error) {
	vm := ClaimedVM{Kind: "sandbox", Label: "sandbox"}
	err := tx.QueryRow(ctx, `
		UPDATE sandboxes SET claimed_at = now(), updated_at = now() WHERE id = (
		  SELECT id FROM sandboxes WHERE host_id = $1 AND status = 'provisioning' AND claimed_at IS NULL
		  ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, image, vcpu, memory_mib, disk_gib, disk,
		  CASE WHEN expires_at IS NULL THEN $2::int ELSE $3::int END`, hostID, foreverMinutes, maxSandboxHours*60).
		Scan(&vm.ID, &vm.Image, &vm.VCPU, &vm.MemoryMiB, &vm.DiskGiB, &vm.Disk, &vm.TimeoutMinutes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &vm, err
}

// reportSandbox menerapkan laporan agent. "ready" dari agent berarti terminal sudah bisa dibuka.
func (s *Store) reportSandbox(ctx context.Context, hostID, id, status, reason string) error {
	if status == VMReady {
		status = VMRunning
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var cur string
		err := tx.QueryRow(ctx, `SELECT status FROM sandboxes WHERE id = $1 AND host_id = $2 FOR UPDATE`, id, hostID).Scan(&cur)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil || cur == status {
			return err
		}
		if !CanTransition(cur, status) && !(cur == VMBooting && status == VMRunning) {
			return fmt.Errorf("%w: %s -> %s", ErrConflict, cur, status)
		}
		// Berhenti sendiri (dimatikan dari dalam) juga kabar untuk pemiliknya.
		if status == VMFailed || (status == VMDestroyed && cur == VMRunning) {
			if err := notifySandbox(ctx, tx, `s.id = $1`, "sandbox_failed", "warn", "Sandbox berhenti: ", "VM berhenti sebelum waktunya habis. Isinya sudah dihapus.", id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			UPDATE sandboxes SET status = $2, updated_at = now(), failure_reason = coalesce(nullif($3, ''), failure_reason),
			  booted_at    = CASE WHEN $2 = 'running' THEN now() ELSE booted_at END,
			  stopped_at   = CASE WHEN $2 IN ('failed', 'destroyed') THEN coalesce(stopped_at, now()) ELSE stopped_at END,
			  destroyed_at = CASE WHEN $2 = 'destroyed' THEN now() ELSE destroyed_at END,
			  ports        = CASE WHEN $2 IN ('failed', 'destroyed') THEN '[]' ELSE ports END
			WHERE id = $1`, id, status, truncate(reason, 500))
		return err
	})
}

// notifySandbox memberi tahu pemilik semua sandbox yang cocok dengan where, sekali per jenis.
func notifySandbox(ctx context.Context, tx pgx.Tx, where, kind, severity, title, body string, args ...any) error {
	n := len(args)
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO notifications (audience, user_id, kind, severity, title, body, link, dedupe_key)
		SELECT 'user', s.user_id, $%d, $%d, $%d || s.name, $%d, '#/sandboxes', $%d || ':' || s.id
		FROM sandboxes s WHERE s.user_id IS NOT NULL AND `+where+`
		ON CONFLICT (dedupe_key) DO NOTHING`, n+1, n+2, n+3, n+4, n+1), append(args, kind, severity, title, body)...)
	return err
}

func (s *Store) sandboxes(ctx context.Context, where string, args ...any) ([]Sandbox, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+sandboxCols+` FROM sandboxes s WHERE `+where+` ORDER BY s.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Sandbox])
}

// UserSandboxes: yang masih ada. Yang gagal diberitahukan lewat notifikasi.
func (s *Store) UserSandboxes(ctx context.Context, userID int64) ([]Sandbox, error) {
	return s.sandboxes(ctx, `s.user_id = $1 AND `+sandboxAlive, userID)
}

// UserSandbox: sandbox hidup milik user ini; milik orang lain sama dengan tidak ada.
func (s *Store) UserSandbox(ctx context.Context, userID int64, id string) (*Sandbox, error) {
	l, err := s.sandboxes(ctx, `s.user_id = $1 AND s.id = $2 AND `+sandboxAlive, userID, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrNotFound
	}
	return &l[0], nil
}

// ExtendSandbox menambah waktu, paling lama MaxHours sejak dibuat.
func (s *Store) ExtendSandbox(ctx context.Context, userID int64, id string, hours int) error {
	if hours < 1 || hours > maxSandboxHours {
		return ErrInvalidValue
	}
	cfg, err := s.SandboxSettings(ctx)
	if err != nil {
		return err
	}
	if _, err := s.UserSandbox(ctx, userID, id); err != nil {
		return err
	}
	var draining bool
	if err := s.Pool.QueryRow(ctx, `SELECT h.upgrade_requested_at IS NOT NULL FROM sandboxes s JOIN hosts h ON h.id = s.host_id WHERE s.id = $1`, id).Scan(&draining); err != nil {
		return err
	}
	if draining {
		return fmt.Errorf("%w: host sandbox ini menunggu upgrade, jadi waktunya tidak bisa ditambah", ErrConflict)
	}
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandboxes SET expires_at = least(expires_at + make_interval(hours => $3), created_at + make_interval(hours => $4)),
		  warned_at = NULL, updated_at = now()
		WHERE id = $1 AND user_id = $2 AND status IN ('provisioning', 'booting', 'running')
		  AND expires_at > now() AND expires_at < created_at + make_interval(hours => $4)`, id, userID, hours, cfg.MaxHours)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSandboxTime
	}
	return err
}

// StopSandbox meminta penghapusan; agent mengerjakannya lewat heartbeat. userID 0 = admin.
func (s *Store) StopSandbox(ctx context.Context, userID int64, id string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandboxes SET status = 'stopping', stopped_at = now(), updated_at = now(), ports = '[]'
		WHERE id = $1 AND ($2::bigint = 0 OR user_id = $2) AND status IN ('provisioning', 'booting', 'running')`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SetSandboxPorts menyimpan port yang sedang dipublikasikan, supaya daftar tidak perlu bertanya ke VM.
func (s *Store) SetSandboxPorts(ctx context.Context, id string, ports []SandboxPort) error {
	b, err := json.Marshal(append([]SandboxPort{}, ports...))
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `UPDATE sandboxes SET ports = $2::jsonb, updated_at = now() WHERE id = $1 AND status = 'running'`, id, string(b))
	return err
}

// AdminSandbox: baris di halaman admin. Tidak memuat alamat port milik pengguna.
type AdminSandbox struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Owner     string    `json:"owner"`
	HostID    string    `json:"host_id"`
	Host      string    `json:"host"`
	VCPU      int       `json:"vcpu"`
	MemoryMiB int       `json:"memory_mib"`
	DiskGiB   int       `json:"disk_gib"`
	Status    string    `json:"status"`
	Ports     int       `json:"ports"`
	CreatedAt time.Time `json:"created_at"`

	ExpiresAt *time.Time `json:"expires_at"` // null = tanpa batas
}

type SandboxPage struct {
	Page[AdminSandbox]
	Settings SandboxSettings `json:"settings"`
	Used     Capacity        `json:"used"`
	Total    Capacity        `json:"capacity"`
	// Ready dan Hosts: berapa host yang mendukung sandbox dari semua host yang terdaftar.
	Ready int `json:"ready_hosts"`
	Hosts int `json:"hosts"`
}

func (s *Store) SandboxesPage(ctx context.Context, f Query) (*SandboxPage, error) {
	const from = ` FROM sandboxes s JOIN hosts h ON h.id = s.host_id LEFT JOIN users u ON u.id = s.user_id WHERE ` + sandboxAlive
	const match = `strpos(lower(s.name || ' ' || coalesce(u.username, '') || ' ' || h.name), lower($1)) > 0`
	p := &SandboxPage{}
	var err error
	if p.Settings, err = s.SandboxSettings(ctx); err != nil {
		return nil, err
	}
	var total, all int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+match+`)::int, count(*)::int,
		coalesce(sum(s.vcpu), 0)::int, coalesce(sum(s.memory_mib), 0)::int, coalesce(sum(s.disk_gib), 0)::int`+from, f.Q).
		Scan(&total, &all, &p.Used.VCPU, &p.Used.MemoryMiB, &p.Used.DiskGiB); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `
		SELECT coalesce(sum(h.vcpu_total), 0)::int, coalesce(sum(h.memory_mib_total), 0)::int, coalesce(sum(h.disk_gib_total), 0)::int,
		  count(*) FILTER (WHERE `+sandboxHostSQL+`)::int, count(*)::int
		FROM hosts h WHERE h.status <> 'revoked'`, interval(liveWindow)).
		Scan(&p.Total.VCPU, &p.Total.MemoryMiB, &p.Total.DiskGiB, &p.Ready, &p.Hosts); err != nil {
		return nil, err
	}
	p.Page = newPage[AdminSandbox](f.Page, total, all)
	rows, err := s.Pool.Query(ctx, `
		SELECT s.id, s.name, coalesce(u.username, ''), h.id, h.name, s.vcpu, s.memory_mib, s.disk_gib, s.status,
		  jsonb_array_length(s.ports), s.created_at, s.expires_at`+from+` AND `+match+`
		ORDER BY s.created_at DESC, s.id LIMIT $2 OFFSET $3`, f.Q, perPage, p.offset())
	if err != nil {
		return nil, err
	}
	p.Items, err = pgx.AppendRows(p.Items, rows, pgx.RowToStructByPos[AdminSandbox])
	return p, err
}

// ReconcileSandboxes: peringatan dan penghentian menurut waktu, pemilik yang tidak aktif, dan
// sandbox yang macet sebelum siap.
func (s *Store) ReconcileSandboxes(ctx context.Context, bootTimeout time.Duration) (int64, error) {
	var n int64
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := notifySandbox(ctx, tx, `s.id IN (SELECT id FROM sandboxes WHERE status = 'running' AND warned_at IS NULL AND expires_at < now() + $1::interval)`,
			"sandbox_expiring", "warn", "Waktu sandbox hampir habis: ", "Sandbox dan isinya dihapus permanen saat waktunya habis. Perpanjang bila masih dipakai.", interval(sandboxWarn)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE sandboxes SET warned_at = now()
			WHERE status = 'running' AND warned_at IS NULL AND expires_at < now() + $1::interval`, interval(sandboxWarn)); err != nil {
			return err
		}
		// Tidak pernah diambil agent: tidak ada yang perlu dibersihkan di host.
		const lost = `s.status = 'provisioning' AND ((s.claimed_at IS NULL AND s.created_at < now() - $1::interval) OR s.claimed_at < now() - $2::interval)`
		if err := notifySandbox(ctx, tx, lost, "sandbox_failed", "warn", "Sandbox gagal dibuat: ", "Host tidak menyalakan VM tepat waktu. Coba buat lagi.", interval(sandboxClaimWait), interval(LeaseDuration)); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE sandboxes s SET status = 'failed', failure_reason = 'tidak dinyalakan host tepat waktu', stopped_at = now(), updated_at = now()
			WHERE `+lost, interval(sandboxClaimWait), interval(LeaseDuration))
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		tag, err = tx.Exec(ctx, `
			UPDATE sandboxes s SET status = 'stopping', stopped_at = now(), updated_at = now(), ports = '[]',
			  failure_reason = CASE WHEN s.expires_at < now() THEN 'waktu habis' WHEN s.status = 'booting' THEN 'boot timeout' ELSE 'akun tidak aktif' END
			WHERE s.status IN ('provisioning', 'booting', 'running') AND (s.expires_at < now()
			  OR (s.status = 'booting' AND s.created_at < now() - $1::interval)
			  OR s.user_id IS NULL OR EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND u.disabled))`, interval(bootTimeout))
		n += tag.RowsAffected()
		return err
	})
	return n, err
}

// failHostSandboxes menandai gagal semua sandbox di host yang mati atau dicabut.
func failHostSandboxes(ctx context.Context, tx pgx.Tx, hosts, reason string, args ...any) error {
	where := `s.status IN ('provisioning', 'booting', 'running', 'stopping') AND s.host_id IN (` + hosts + `)`
	if err := notifySandbox(ctx, tx, where, "sandbox_failed", "warn", "Sandbox berhenti: ", "Host-nya mati atau dilepas. Isinya hilang; buat sandbox baru untuk melanjutkan.", args...); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE sandboxes s SET status = 'failed', failure_reason = '`+reason+`', stopped_at = coalesce(stopped_at, now()), updated_at = now(), ports = '[]'
		WHERE `+where, args...)
	return err
}
