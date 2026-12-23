package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/jackc/pgx/v5"
)

// maxHostDisks: agent melaporkan paling banyak 12.
const maxHostDisks = 16

// hostDisksSQL: disk host h yang boleh menerima VM baru, dengan sisa ruangnya. Yang dihitung semua
// VM yang belum destroyed, sama dengan hostFreeSQL.
const hostDisksSQL = `
	SELECT d.path, d.vm_gib - coalesce((SELECT sum(m.disk_gib) FROM machines m
	    WHERE m.host_id = h.id AND m.disk = d.path AND m.status <> 'destroyed'), 0) AS free
	FROM jsonb_to_recordset(h.disk_state) AS d(path text, vm_gib int, ready bool)
	WHERE d.path = ANY(h.disks) AND d.ready`

// HostDisk adalah satu disk host di konsol.
type HostDisk struct {
	hoststats.Disk
	Selected bool `json:"selected"`
	Missing  bool `json:"missing"` // dipilih, tetapi tidak ada lagi dalam laporan agent
	UsedGiB  int  `json:"used_gib"`
}

func hostDisks(selected []string, state []hoststats.Disk, used map[string]int) []HostDisk {
	out := []HostDisk{}
	if state == nil {
		return out // agent lama
	}
	for _, d := range state {
		out = append(out, HostDisk{Disk: d, Selected: slices.Contains(selected, d.Path), UsedGiB: used[d.Path]})
	}
	for _, p := range selected {
		if !slices.ContainsFunc(state, func(d hoststats.Disk) bool { return d.Path == p }) {
			out = append(out, HostDisk{Disk: hoststats.Disk{Path: p, Mount: p}, Selected: true, Missing: true, UsedGiB: used[p]})
		}
	}
	return out
}

// reportedDisks mengambil disk dari info agent. Isinya dibatasi di sini karena dipakai langsung di query.
func reportedDisks(info json.RawMessage) []hoststats.Disk {
	var i struct {
		Disks []hoststats.Disk `json:"disks"`
	}
	if json.Unmarshal(info, &i) != nil || len(i.Disks) == 0 || len(i.Disks) > maxHostDisks {
		return nil
	}
	for k := range i.Disks {
		d := &i.Disks[k]
		d.VMGiB = min(max(d.VMGiB, 0), 1<<24)
		d.Problem = truncate(d.Problem, 300)
		d.Ready = d.Ready && d.Problem == ""
	}
	return i.Disks
}

// diskTotalSQL: kapasitas disk host = jumlah disk terpilih yang sedang terpasang.
const diskTotalSQL = `(SELECT least(coalesce(sum(d.vm_gib), 0), 1 << 30)::int
	FROM jsonb_to_recordset(disk_state) AS d(path text, vm_gib int) WHERE d.path = ANY(disks))`

// SetHostDisks mengganti disk yang boleh dipakai VM baru. VM di disk yang dilepas berjalan sampai selesai.
func (s *Store) SetHostDisks(ctx context.Context, id string, paths []string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var now []string
		var state []hoststats.Disk
		if err := tx.QueryRow(ctx, `SELECT disks, disk_state FROM hosts WHERE id = $1 AND status <> 'revoked' FOR UPDATE`, id).Scan(&now, &state); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if state == nil {
			return fmt.Errorf("%w: Agent di host ini belum mendukung pilihan disk. Upgrade agent dulu.", ErrConflict)
		}
		pick := []string{}
		for _, p := range paths {
			i := slices.IndexFunc(state, func(d hoststats.Disk) bool { return d.Path == p })
			if !slices.Contains(now, p) && (i < 0 || state[i].Problem != "") {
				return fmt.Errorf("%w: Disk ini tidak bisa dipakai VM. Muat ulang halaman.", ErrConflict)
			}
			if !slices.Contains(pick, p) {
				pick = append(pick, p)
			}
		}
		if len(pick) == 0 {
			return fmt.Errorf("%w: Pilih sedikitnya satu disk.", ErrInvalidValue)
		}
		if _, err := tx.Exec(ctx, `UPDATE hosts SET disks = $2 WHERE id = $1`, id, pick); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE hosts SET disk_gib_total = `+diskTotalSQL+` WHERE id = $1`, id)
		return err
	})
}

// HostDisks: disk yang dipilih admin, supaya agent menyiapkan image di sana.
func (s *Store) HostDisks(ctx context.Context, hostID string) (paths []string, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT disks FROM hosts WHERE id = $1`, hostID).Scan(&paths)
	return paths, err
}

// pickDisk memilih disk dengan sisa terbanyak untuk VM baru. Host sudah dikunci dan VM-nya muat.
func pickDisk(ctx context.Context, tx pgx.Tx, hostID string) (path string, err error) {
	err = tx.QueryRow(ctx, `SELECT x.path FROM hosts h, LATERAL (`+hostDisksSQL+`) x WHERE h.id = $1 ORDER BY x.free DESC, x.path LIMIT 1`, hostID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil // agent lama: hanya disk utama
	}
	return path, err
}
