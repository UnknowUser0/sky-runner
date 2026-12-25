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
	ErrSandboxHost  = errors.New("Belum ada host yang siap menjalankan sandbox dengan OS ini.")
	ErrSandboxName  = errors.New("Nama ini sudah dipakai sandbox Anda yang lain.")
	ErrSandboxHours = errors.New("Pilihan durasi ini baru saja dinonaktifkan atau dihapus admin. Pilih yang lain.")
	ErrSandboxSize  = errors.New("Ukuran ini baru saja dinonaktifkan atau dihapus admin. Pilih ukuran lain.")
	ErrSandboxWait  = errors.New("Sandbox sedang dibangunkan. Bila host-nya penuh, ia menunggu sampai ada tempat.")
	ErrSandboxWake  = errors.New("Sandbox gagal dibangunkan. Berkasnya masih ada. Coba lagi, atau hubungi admin.")
	ErrSandboxPause = errors.New("Sandbox ini tidak bisa dijeda: tidak sedang berjalan, atau agent di host-nya masih versi lama.")
)

const (
	settingSandbox  = "sandbox"
	maxSandboxHours = 30 * 24
	// SandboxForever sebagai durasi: tidak pernah tidur, hanya untuk admin.
	SandboxForever = -1
	// foreverMinutes: 100 tahun. Agent selalu memasang batas waktu di sisinya; sandbox diatur dari sini.
	foreverMinutes = 100 * 365 * 24 * 60
	// maxSandboxOptions: banyaknya ukuran, dan banyaknya durasi.
	maxSandboxOptions = 20
	defaultSleepDays  = 7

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

// SandboxDuration: lama tanpa terminal atau SSH sebelum tidur. Off: hanya admin yang bisa memakainya.
type SandboxDuration struct {
	Hours int  `json:"hours"`
	Off   bool `json:"off"`
}

// SandboxSettings: jatah semua sandbox (batas atas, bukan ruang yang dikunci). Jatah 0 = fitur mati.
type SandboxSettings struct {
	VCPU      int `json:"vcpu"`
	MemoryMiB int `json:"memory_mib"`
	DiskGiB   int `json:"disk_gib"`
	PerUser   int `json:"per_user"`
	// SleepDays: sandbox yang tidur selama ini dihapus.
	SleepDays int `json:"sleep_days"`
	// Sizes: urutannya dipakai di formulir. Durations: urut naik.
	Sizes     []SandboxSize     `json:"sizes"`
	Durations []SandboxDuration `json:"durations"`
}

func (c SandboxSettings) Enabled() bool { return c.VCPU > 0 && c.MemoryMiB > 0 && c.DiskGiB > 0 }

func parseSandboxSettings(b []byte) SandboxSettings {
	c := SandboxSettings{PerUser: 1}
	_ = json.Unmarshal(b, &c)
	if c.Durations == nil { // disimpan sebelum v0.8.0
		var old struct{ Hours []int }
		_ = json.Unmarshal(b, &old)
		for _, h := range old.Hours {
			c.Durations = append(c.Durations, SandboxDuration{Hours: h})
		}
	}
	return c.withDefaults()
}

// withDefaults melengkapi setelan yang disimpan sebelum bagian itu bisa diatur.
func (c SandboxSettings) withDefaults() SandboxSettings {
	if c.Sizes == nil {
		c.Sizes = defaultSandboxSizes()
	}
	if c.Durations == nil {
		c.Durations = []SandboxDuration{{Hours: 1}, {Hours: 4}, {Hours: 12}, {Hours: 24}}
	}
	if c.SleepDays == 0 {
		c.SleepDays = defaultSleepDays
	}
	return c
}

// SizesFor: ukuran yang boleh dipakai. Admin boleh memakai yang nonaktif.
func (c SandboxSettings) SizesFor(admin bool) []SandboxSize {
	return slices.DeleteFunc(slices.Clone(c.Sizes), func(s SandboxSize) bool { return s.Off && !admin })
}

// HoursFor: durasi yang boleh dipilih, dalam jam.
func (c SandboxSettings) HoursFor(admin bool) []int {
	out := []int{}
	for _, d := range c.Durations {
		if !d.Off || admin {
			out = append(out, d.Hours)
		}
	}
	return out
}

func (c SandboxSettings) valid() bool {
	if min(c.VCPU, c.MemoryMiB, c.DiskGiB) < 0 || max(c.VCPU, c.MemoryMiB, c.DiskGiB) > 1<<30 ||
		c.PerUser < 1 || c.PerUser > 100 || c.SleepDays < 1 || c.SleepDays > 365 {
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
	for i, d := range c.Durations { // sudah diurutkan
		if d.Hours < 1 || d.Hours > maxSandboxHours || (i > 0 && d.Hours == c.Durations[i-1].Hours) {
			return false
		}
	}
	return len(c.Sizes) > 0 && len(c.Sizes) <= maxSandboxOptions && len(c.Durations) > 0 && len(c.Durations) <= maxSandboxOptions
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
	slices.SortFunc(c.Durations, func(a, b SandboxDuration) int { return a.Hours - b.Hours })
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
	Hours     *int          `json:"idle_hours"` // durasi pilihan pemiliknya; null = tidak pernah tidur
	SleepAt   *time.Time    `json:"sleep_at"`   // saat menyala: tidur bila sampai saat ini tidak ada yang tersambung
	SleptAt   *time.Time    `json:"-"`
	Waking    bool          `json:"waking"`    // tidur, tetapi sudah diminta bangun
	WakeError string        `json:"-"`         // sebab gagal bangun terakhir
	WakeFail  bool          `json:"wake_fail"` // diisi dari WakeError; sebabnya sendiri untuk admin
	HostID    string        `json:"-"`
	Paused    bool          `json:"paused"`           // tidur karena dijeda, bukan karena tidak dipakai
	HostGone  bool          `json:"host_gone"`        // tidur, dan host yang menyimpan disknya hilang
	BackupAt  *time.Time    `json:"backup_at"`        // cadangan terakhir; null juga bila cadangan mati
	BackupOld bool          `json:"backup_old"`       // isinya berubah sejak itu: melanjutkan dari cadangan harus disetujui
	DeleteAt  *time.Time    `json:"delete_at" db:"-"` // saat tidur: dihapus bila tidak dibuka sampai saat ini
}

const (
	// sandboxWaking: pemiliknya masih menunggu. Yang tidak pernah tidur bangun sendiri setelah host-nya
	// dimulai ulang, kecuali gagal.
	sandboxWaking = `(s.status IN ('suspending', 'sleeping') AND (coalesce(s.wake_requested_at > now() - interval '2 minutes', false)
	  OR (s.status = 'sleeping' AND s.idle_minutes IS NULL AND s.failure_reason IS NULL)))`
	// sandboxSleepAt dan sandboxWakeError dipakai halaman pengguna dan admin.
	sandboxSleepAt   = `CASE WHEN s.status = 'running' THEN s.active_at + make_interval(mins => s.idle_minutes) END`
	sandboxWakeError = `CASE WHEN s.status = 'sleeping' THEN coalesce(nullif(s.failure_reason, '` + pausedReason + `'), '') ELSE '' END`
	// sandboxPaused: dijeda lewat konsol. Disimpan di failure_reason, jadi yang tidak pernah tidur pun tidak
	// bangun sendiri; bangun menghapusnya.
	sandboxPaused = `coalesce(s.failure_reason = '` + pausedReason + `', false)`
	sandboxCols   = `s.id, s.name, s.image, s.vcpu, s.memory_mib, s.disk_gib, s.status, s.ports, s.created_at,
	  ceil(s.idle_minutes / 60.0)::int, ` + sandboxSleepAt + `, CASE WHEN s.status = 'sleeping' THEN s.slept_at END, ` + sandboxWaking + `,
	  ` + sandboxWakeError + `, ` + sandboxWakeError + ` <> '', s.host_id, ` + sandboxPaused + `, ` + sandboxHostGone + `, s.backup_at, s.home_host_id IS NULL AND NOT ` + backupFresh
	sandboxHostGone = `(s.status = 'sleeping' AND EXISTS (SELECT 1 FROM hosts h WHERE h.id = s.host_id AND ` + hostGoneSQL + `))`
)

// sandboxAlive: masih memakai jatah sandbox (stopping belum benar-benar hilang dari host). Yang tidur
// hanya memakai jatah disk: sandboxUsed.
const (
	sandboxAlive = `s.status IN ('provisioning', 'booting', 'running', 'suspending', 'sleeping', 'stopping')`
	sandboxUsed  = `coalesce(sum(s.vcpu) FILTER (WHERE s.status <> 'sleeping'), 0)::int,
	  coalesce(sum(s.memory_mib) FILTER (WHERE s.status <> 'sleeping'), 0)::int, coalesce(sum(s.disk_gib), 0)::int`
)

// hostSleepsSQL: agent sebelum v0.8 belum bisa menidurkan sandbox. Di sana sandbox lama tetap dihapus
// saat waktunya habis, seperti saat dibuat.
const hostSleepsSQL = `(h.agent_version <> '' AND h.agent_version !~ '^v?0\.[0-7]\.')`

// sandboxHostSQL: host yang bisa menjalankan sandbox memakai image arsitektur aslinya. prefix: ekspresi
// SQL untuk images.OS.Prefix. Base image sebelum v0.8 masih berisi Ubuntu 24.04.
func sandboxHostSQL(prefix string) string {
	return `(h.status = 'active' AND h.upgrade_requested_at IS NULL AND h.last_heartbeat_at > now() - $1::interval
	AND ` + hostSleepsSQL + `
	AND EXISTS (SELECT 1 FROM jsonb_array_elements(h.image_state) e
	  WHERE e->>'id' = ` + nativeImageSQL(prefix) + ` AND e->>'version' <> '' AND e->>'version' !~ '^(image-)?v?0\.[0-7]\.')
	AND ` + nativeImageSQL(prefix) + ` = ANY(h.images))`
}

func nativeImageSQL(prefix string) string {
	return `(` + prefix + ` || CASE WHEN h.info->>'arch' = 'arm64' THEN '-arm64' ELSE '-x64' END)`
}

// SandboxOS adalah satu pilihan OS. Ready: ada host yang siap menjalankannya.
type SandboxOS struct {
	ID    string `json:"id"`
	Ready bool   `json:"ready"`
}

func (s *Store) SandboxOSes(ctx context.Context) ([]SandboxOS, error) {
	out := make([]SandboxOS, len(images.OSes))
	for i, o := range images.OSes {
		out[i].ID = o.ID
		if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM hosts h WHERE `+sandboxHostSQL("$2::text")+`)`, interval(liveWindow), o.Prefix).Scan(&out[i].Ready); err != nil {
			return nil, err
		}
	}
	return out, nil
}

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
// permintaan ditolak dengan alasannya. hours: durasi sebelum tidur, atau SandboxForever.
func (s *Store) CreateSandbox(ctx context.Context, userID int64, name, os, size string, hours int) (*Sandbox, error) {
	base := slices.IndexFunc(images.OSes, func(o images.OS) bool { return o.ID == os })
	if base < 0 || !sandboxName.MatchString(name) || (hours < 1 && hours != SandboxForever) {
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
		if hours == SandboxForever && !admin {
			return ErrInvalidValue
		}
		if hours != SandboxForever && !slices.Contains(cfg.HoursFor(admin), hours) {
			return ErrSandboxHours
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
			SELECT count(*) FILTER (WHERE s.user_id = $1 AND s.status <> 'stopping')::int, `+sandboxUsed+`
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
			SELECT h.id, `+nativeImageSQL("$2::text")+` FROM hosts h
			LEFT JOIN LATERAL (SELECT sum(m.vcpu) AS vcpu FROM machines m WHERE m.host_id = h.id AND m.status <> 'destroyed') u ON true
			WHERE `+sandboxHostSQL("$2::text")+` ORDER BY coalesce(u.vcpu, 0)::float8 / h.vcpu_total, h.id`, interval(liveWindow), images.OSes[base].Prefix)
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
				INSERT INTO sandboxes AS s (id, user_id, host_id, name, image, vcpu, memory_mib, disk_gib, idle_minutes, disk)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CASE WHEN $9::int > 0 THEN $9::int * 60 END, $10) RETURNING `+sandboxCols,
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

// claimSandbox menyerahkan sandbox yang tempatnya sudah dipesan di host ini, lalu yang tidur dan
// diminta bangun bila vCPU dan RAM-nya muat di free. Disknya sudah terhitung. Terakhir, yang host-nya hilang
// dan punya cadangan: disknya dipulihkan di sini.
func (s *Store) claimSandbox(ctx context.Context, tx pgx.Tx, hostID string, free Capacity) (*ClaimedVM, error) {
	const cols = ` RETURNING id, image, vcpu, memory_mib, disk_gib, disk, booted_at IS NOT NULL, home_host_id IS NOT NULL`
	vm := ClaimedVM{Kind: "sandbox", Label: "sandbox", TimeoutMinutes: foreverMinutes}
	scan := []any{&vm.ID, &vm.Image, &vm.VCPU, &vm.MemoryMiB, &vm.DiskGiB, &vm.Disk, &vm.Resume, &vm.Restore}
	err := tx.QueryRow(ctx, `
		UPDATE sandboxes SET claimed_at = now(), updated_at = now() WHERE id = (
		  SELECT id FROM sandboxes WHERE host_id = $1 AND status = 'provisioning' AND claimed_at IS NULL
		  ORDER BY created_at LIMIT 1 FOR UPDATE SKIP LOCKED)`+cols, hostID).Scan(scan...)
	if !errors.Is(err, pgx.ErrNoRows) {
		return &vm, err
	}
	waiting := `s.status = 'sleeping' AND ` + sandboxWaking + ` AND s.vcpu <= $2 AND s.memory_mib <= $3
	  AND (s.host_id = $1 OR ($5 AND s.disk_gib <= $4 AND s.backup_at IS NOT NULL AND s.home_host_id IS DISTINCT FROM $1
	    AND (s.home_host_id IS NOT NULL OR ` + backupFresh + `)
	    AND EXISTS (SELECT 1 FROM hosts h WHERE h.id = s.host_id AND ` + hostGoneSQL + `)
	    AND EXISTS (SELECT 1 FROM hosts h WHERE h.id = $1 AND h.status = 'active' AND h.upgrade_requested_at IS NULL AND ` + hostRestoresSQL + `
	      AND s.image = ANY(h.images) AND (s.image LIKE '%-arm64') = coalesce(h.info->>'arch' = 'arm64', false))))
	  AND EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND NOT u.disabled)
	  AND (s.wake_requested_at IS NOT NULL OR s.slept_at < now() - interval '30 seconds')`
	// Kunci yang sama dengan CreateSandbox, tanpa menunggu: host sudah terkunci di sini, dan
	// CreateSandbox mengambil keduanya dalam urutan sebaliknya. Yang gagal mencoba lagi di claim berikutnya.
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sandboxes s WHERE `+waiting+`)`, hostID, free.VCPU, free.MemoryMiB, free.DiskGiB, s.Backups).Scan(&ok); err != nil || !ok {
		return nil, err
	}
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(7340015)`).Scan(&ok); err != nil || !ok {
		return nil, err
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, settingSandbox).Scan(&raw); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	cfg := parseSandboxSettings(raw)
	var used Capacity
	if err := tx.QueryRow(ctx, `SELECT `+sandboxUsed+` FROM sandboxes s WHERE `+sandboxAlive).Scan(&used.VCPU, &used.MemoryMiB, &used.DiskGiB); err != nil {
		return nil, err
	}
	disk, err := pickDisk(ctx, tx, hostID)
	if err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `
		UPDATE sandboxes SET status = 'provisioning', claimed_at = now(), updated_at = now(), wake_requested_at = NULL, failure_reason = NULL,
		  host_id = $1, disk = CASE WHEN host_id = $1 THEN disk ELSE $6 END,
		  home_host_id = CASE WHEN host_id <> $1 THEN coalesce(home_host_id, host_id) WHEN home_host_id <> $1 THEN home_host_id END,
		  home_disk = CASE WHEN host_id <> $1 AND home_host_id IS NULL THEN disk ELSE home_disk END
		WHERE id = (SELECT s.id FROM sandboxes s WHERE `+waiting+`
		  ORDER BY s.host_id <> $1, s.wake_requested_at NULLS LAST, s.slept_at LIMIT 1 FOR UPDATE SKIP LOCKED)`+cols,
		hostID, min(free.VCPU, cfg.VCPU-used.VCPU), min(free.MemoryMiB, cfg.MemoryMiB-used.MemoryMiB), free.DiskGiB, s.Backups, disk).Scan(scan...)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &vm, err
}

// WakeSandbox mencatat bahwa pemiliknya menunggu; host menyalakannya begitu ada tempat. Dipanggil
// berulang selama menunggu.
func (s *Store) WakeSandbox(ctx context.Context, userID int64, id string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE sandboxes s SET wake_requested_at = now(), failure_reason = NULL,
		  updated_at = CASE WHEN `+sandboxWaking+` THEN s.updated_at ELSE now() END
		WHERE s.id = $1 AND s.user_id = $2 AND s.status IN ('suspending', 'sleeping')`, id, userID)
	return err
}

// TouchSandbox: ada terminal atau SSH yang tersambung. updated_at sengaja tidak berubah, supaya konsol
// yang terbuka tidak memuat ulang terus.
func (s *Store) TouchSandbox(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE sandboxes SET active_at = now() WHERE id = $1 AND status = 'running'`, id)
	return err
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
		// Agent lama menghapus VM yang dimatikan dari dalam.
		if status == VMFailed || (status == VMDestroyed && cur == VMRunning) {
			if err := notifySandbox(ctx, tx, `s.id = $1`, "sandbox_failed", "warn", "Sandbox berhenti: ", "VM berhenti dan isinya sudah dihapus.", id); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `
			UPDATE sandboxes SET status = $2, updated_at = now(), failure_reason = coalesce(nullif($3, ''), failure_reason),
			  booted_at    = CASE WHEN $2 = 'running' THEN now() ELSE booted_at END,
			  active_at    = CASE WHEN $2 = 'running' THEN now() ELSE active_at END,
			  slept_at     = CASE WHEN $2 = 'sleeping' THEN now() ELSE slept_at END,
			  -- Gagal bangun: jangan dicoba terus sampai pemiliknya meminta lagi.
			  wake_requested_at = CASE WHEN $2 = 'sleeping' AND $3 <> '' THEN NULL ELSE wake_requested_at END,
			  home_host_id = CASE WHEN $2 <> 'running' THEN home_host_id END,
			  home_disk    = CASE WHEN $2 <> 'running' THEN home_disk END,
			  stopped_at   = CASE WHEN $2 IN ('failed', 'destroyed') THEN coalesce(stopped_at, now()) ELSE stopped_at END,
			  destroyed_at = CASE WHEN $2 = 'destroyed' THEN now() ELSE destroyed_at END,
			  ports        = CASE WHEN $2 IN ('failed', 'destroyed', 'sleeping') THEN '[]' ELSE ports END
			WHERE id = $1`, id, status, truncate(reason, 500))
		return err
	})
}

// notifySandbox memberi tahu pemilik semua sandbox yang cocok dengan where, sekali per jenis dan per
// kali tidur.
func notifySandbox(ctx context.Context, tx pgx.Tx, where, kind, severity, title, body string, args ...any) error {
	n := len(args)
	_, err := tx.Exec(ctx, fmt.Sprintf(`
		INSERT INTO notifications (audience, user_id, kind, severity, title, body, link, dedupe_key)
		SELECT 'user', s.user_id, $%d, $%d, $%d || s.name, $%d, '#/sandboxes', $%d || ':' || s.id || ':' || coalesce(extract(epoch FROM s.slept_at)::bigint::text, '')
		FROM sandboxes s WHERE s.user_id IS NOT NULL AND `+where+`
		ON CONFLICT (dedupe_key) DO NOTHING`, n+1, n+2, n+3, n+4, n+1), append(args, kind, severity, title, body)...)
	return err
}

func (s *Store) sandboxes(ctx context.Context, where string, args ...any) ([]Sandbox, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+sandboxCols+` FROM sandboxes s WHERE `+where+` ORDER BY s.created_at DESC`, args...)
	if err != nil {
		return nil, err
	}
	l, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Sandbox])
	for i := range l {
		if !s.Backups {
			l[i].BackupAt = nil
		}
	}
	if err != nil || !slices.ContainsFunc(l, func(b Sandbox) bool { return b.SleptAt != nil }) {
		return l, err
	}
	cfg, err := s.SandboxSettings(ctx)
	for i := range l {
		l[i].DeleteAt = cfg.deleteAt(l[i].SleptAt)
	}
	return l, err
}

func (c SandboxSettings) deleteAt(slept *time.Time) *time.Time {
	if slept == nil {
		return nil
	}
	t := slept.AddDate(0, 0, c.SleepDays)
	return &t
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

// StopSandbox meminta penghapusan; agent mengerjakannya lewat heartbeat. userID 0 = admin.
func (s *Store) StopSandbox(ctx context.Context, userID int64, id string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandboxes SET status = 'stopping', stopped_at = now(), updated_at = now(), ports = '[]'
		WHERE id = $1 AND ($2::bigint = 0 OR user_id = $2) AND status IN ('provisioning', 'booting', 'running', 'suspending', 'sleeping')`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

const pausedReason = "dijeda"

// PauseSandbox menidurkan sandbox yang berjalan atas permintaan orang: vCPU dan RAM-nya lepas, disknya
// tetap ada. userID 0 = admin.
func (s *Store) PauseSandbox(ctx context.Context, userID int64, id string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sandboxes s SET status = 'suspending', failure_reason = '`+pausedReason+`', wake_requested_at = NULL, updated_at = now(), ports = '[]'
		FROM hosts h WHERE h.id = s.host_id AND `+hostSleepsSQL+`
		  AND s.id = $1 AND ($2::bigint = 0 OR s.user_id = $2) AND s.status = 'running'`, id, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrSandboxPause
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

	Hours     *int       `json:"idle_hours"` // seperti di Sandbox
	SleepAt   *time.Time `json:"sleep_at"`
	SleptAt   *time.Time `json:"-"`
	Waking    bool       `json:"waking"`
	WakeError string     `json:"wake_error"`
	DeleteAt  *time.Time `json:"delete_at" db:"-"`
	Paused    bool       `json:"paused"`
	HostGone  bool       `json:"host_gone"` // seperti di Sandbox
	BackupAt  *time.Time `json:"backup_at"`
	BackupOld bool       `json:"backup_old"`
	// BackupErr: sebab cadangan terakhir gagal; agent mencobanya lagi sendiri.
	BackupErr string `json:"backup_error"`
}

type SandboxPage struct {
	Page[AdminSandbox]
	Settings SandboxSettings `json:"settings"`
	Used     Capacity        `json:"used"`
	Total    Capacity        `json:"capacity"`
	// Ready dan Hosts: berapa host yang mendukung sandbox dari semua host yang terdaftar.
	Ready int `json:"ready_hosts"`
	Hosts int `json:"hosts"`
	// Backups: cadangan ke S3 sudah diatur di server.
	Backups bool `json:"backups"`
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
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE `+match+`)::int, count(*)::int, `+sandboxUsed+from, f.Q).
		Scan(&total, &all, &p.Used.VCPU, &p.Used.MemoryMiB, &p.Used.DiskGiB); err != nil {
		return nil, err
	}
	anyOS := make([]string, len(images.OSes))
	for i, o := range images.OSes {
		anyOS[i] = sandboxHostSQL("'" + o.Prefix + "'")
	}
	if err := s.Pool.QueryRow(ctx, `
		SELECT coalesce(sum(h.vcpu_total), 0)::int, coalesce(sum(h.memory_mib_total), 0)::int, coalesce(sum(h.disk_gib_total), 0)::int,
		  count(*) FILTER (WHERE `+strings.Join(anyOS, " OR ")+`)::int, count(*)::int
		FROM hosts h WHERE h.status <> 'revoked'`, interval(liveWindow)).
		Scan(&p.Total.VCPU, &p.Total.MemoryMiB, &p.Total.DiskGiB, &p.Ready, &p.Hosts); err != nil {
		return nil, err
	}
	p.Page = newPage[AdminSandbox](f.Page, total, all)
	rows, err := s.Pool.Query(ctx, `
		SELECT s.id, s.name, coalesce(u.username, ''), h.id, h.name, s.vcpu, s.memory_mib, s.disk_gib, s.status,
		  jsonb_array_length(s.ports), s.created_at, ceil(s.idle_minutes / 60.0)::int, `+sandboxSleepAt+`,
		  CASE WHEN s.status = 'sleeping' THEN s.slept_at END, `+sandboxWaking+`, `+sandboxWakeError+`, `+sandboxPaused+`, `+sandboxHostGone+`,
		  CASE WHEN $4 THEN s.backup_at END, s.home_host_id IS NULL AND NOT `+backupFresh+`, CASE WHEN $4 THEN coalesce(s.backup_error, '') ELSE '' END`+from+` AND `+match+`
		ORDER BY s.created_at DESC, s.id LIMIT $2 OFFSET $3`, f.Q, perPage, p.offset(), s.Backups)
	if err != nil {
		return nil, err
	}
	p.Backups = s.Backups
	p.Items, err = pgx.AppendRows(p.Items, rows, pgx.RowToStructByPos[AdminSandbox])
	for i := range p.Items {
		p.Items[i].DeleteAt = p.Settings.deleteAt(p.Items[i].SleptAt)
	}
	return p, err
}

// ReconcileSandboxes: menidurkan yang tidak dipakai atau yang akunnya nonaktif, menghapus yang terlalu
// lama tidur (dengan peringatan), dan membereskan yang macet sebelum siap.
func (s *Store) ReconcileSandboxes(ctx context.Context, bootTimeout time.Duration) (int64, error) {
	cfg, err := s.SandboxSettings(ctx)
	if err != nil {
		return 0, err
	}
	var n int64
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		exec := func(sql string, args ...any) error {
			tag, err := tx.Exec(ctx, sql, args...)
			n += tag.RowsAffected()
			return err
		}
		if err := notifySandbox(ctx, tx, `s.status = 'running' AND s.active_at + make_interval(mins => s.idle_minutes) < now() + $1::interval
			  AND EXISTS (SELECT 1 FROM hosts h WHERE h.id = s.host_id AND NOT `+hostSleepsSQL+`)`,
			"sandbox_expiring", "warn", "Waktu sandbox hampir habis: ", "Agent di host-nya masih versi lama, jadi sandbox dan isinya dihapus permanen saat waktunya habis. Buka terminalnya bila masih dipakai.", interval(sandboxWarn)); err != nil {
			return err
		}
		// Sehari sebelumnya, atau separuh jalan bila batasnya hanya sehari.
		if err := notifySandbox(ctx, tx, `s.status = 'sleeping' AND s.slept_at < now() - make_interval(hours => $1)`,
			"sandbox_deleting", "warn", "Sandbox segera dihapus: ", "Sudah lama tidur tanpa dibuka. Buka sekali bila isinya masih diperlukan, karena setelah dihapus tidak bisa dikembalikan.", cfg.SleepDays*24-min(24, cfg.SleepDays*12)); err != nil {
			return err
		}
		// Tidak pernah diambil agent: tidak ada yang perlu dibersihkan di host.
		const lost = `s.status = 'provisioning' AND ((s.claimed_at IS NULL AND s.created_at < now() - $1::interval) OR s.claimed_at < now() - $2::interval)`
		if err := exec(`UPDATE sandboxes s SET status = 'sleeping', failure_reason = 'tidak dinyalakan host tepat waktu', slept_at = now(), updated_at = now()
			WHERE s.booted_at IS NOT NULL AND `+lost, interval(sandboxClaimWait), interval(LeaseDuration)); err != nil {
			return err
		}
		if err := notifySandbox(ctx, tx, lost, "sandbox_failed", "warn", "Sandbox gagal dibuat: ", "Host tidak menyalakan VM tepat waktu. Coba buat lagi.", interval(sandboxClaimWait), interval(LeaseDuration)); err != nil {
			return err
		}
		if err := exec(`UPDATE sandboxes s SET status = 'failed', failure_reason = 'tidak dinyalakan host tepat waktu', stopped_at = now(), updated_at = now()
			WHERE `+lost, interval(sandboxClaimWait), interval(LeaseDuration)); err != nil {
			return err
		}
		if err := exec(`
			UPDATE sandboxes s SET status = 'stopping', stopped_at = now(), updated_at = now(), ports = '[]',
			  failure_reason = CASE WHEN s.user_id IS NULL THEN 'akun dihapus' WHEN s.status = 'sleeping' THEN 'terlalu lama tidur' ELSE 'boot timeout' END
			WHERE (s.user_id IS NULL AND s.status IN ('provisioning', 'booting', 'running', 'suspending', 'sleeping'))
			  OR (s.status = 'booting' AND s.booted_at IS NULL AND s.claimed_at < now() - $1::interval)
			  OR (s.status = 'sleeping' AND s.slept_at < now() - make_interval(days => $2))`, interval(bootTimeout), cfg.SleepDays); err != nil {
			return err
		}
		// Host yang dicabut tidak akan melapor bahwa disknya sudah dihapus.
		if err := exec(`UPDATE sandboxes s SET status = 'destroyed', destroyed_at = now(), updated_at = now()
			FROM hosts h WHERE h.id = s.host_id AND h.status = 'revoked' AND s.status = 'stopping'`); err != nil {
			return err
		}
		return exec(`
			UPDATE sandboxes s SET status = CASE WHEN `+hostSleepsSQL+` THEN 'suspending' ELSE 'stopping' END, updated_at = now(), ports = '[]',
			  stopped_at = CASE WHEN `+hostSleepsSQL+` THEN s.stopped_at ELSE now() END, wake_requested_at = NULL
			FROM hosts h WHERE h.id = s.host_id AND ((s.status = 'booting' AND s.booted_at IS NOT NULL AND s.claimed_at < now() - $1::interval)
			  OR (s.status = 'running' AND (s.active_at + make_interval(mins => s.idle_minutes) < now()
			    OR EXISTS (SELECT 1 FROM users u WHERE u.id = s.user_id AND u.disabled))))`, interval(bootTimeout))
	})
	return n, err
}

// sleepHostSandboxes: host mati, tetapi disk sandbox-nya masih ada di sana. Bisa dibuka lagi setelah
// host kembali.
func sleepHostSandboxes(ctx context.Context, tx pgx.Tx, hosts string) error {
	_, err := tx.Exec(ctx, `UPDATE sandboxes s SET status = 'sleeping', slept_at = now(), updated_at = now(), ports = '[]'
		FROM hosts h WHERE h.id = s.host_id AND `+hostSleepsSQL+` AND s.booted_at IS NOT NULL
		  AND s.status IN ('provisioning', 'booting', 'running', 'suspending') AND h.id IN (`+hosts+`)`)
	return err
}

// failHostSandboxes menandai gagal sandbox di host yang dicabut, atau yang tidak bisa tidur di host yang
// mati. and: syarat tambahan.
func failHostSandboxes(ctx context.Context, tx pgx.Tx, hosts, reason, and string, args ...any) error {
	where := sandboxAlive + ` AND s.host_id IN (` + hosts + `) AND ` + and
	if err := notifySandbox(ctx, tx, where, "sandbox_failed", "warn", "Sandbox berhenti: ", "Host-nya mati atau dilepas. Isinya hilang; buat sandbox baru untuk melanjutkan.", args...); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE sandboxes s SET status = 'failed', failure_reason = '`+reason+`', stopped_at = coalesce(stopped_at, now()), updated_at = now(), ports = '[]'
		WHERE `+where, args...)
	return err
}
