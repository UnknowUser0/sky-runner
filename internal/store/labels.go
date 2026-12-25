package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/UnknowUser0/sky-runner/internal/labels"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// LabelRow adalah satu label runs-on beserta ukuran VM-nya.
type LabelRow struct {
	Name      string `json:"name"`
	VCPU      int    `json:"vcpu"`
	MemoryMiB int    `json:"memory_mib"`
	DiskGiB   int    `json:"disk_gib"`
	Enabled   bool   `json:"enabled"`
	Image     string `json:"image"`
}

func (r LabelRow) size() labels.Size {
	return labels.Size{VCPU: r.VCPU, MemoryMiB: r.MemoryMiB, DiskGiB: r.DiskGiB, Image: r.Image}
}

func (s *Store) Labels(ctx context.Context) ([]LabelRow, error) {
	rows, err := s.Pool.Query(ctx, `SELECT name, vcpu, memory_mib, disk_gib, enabled, image FROM labels ORDER BY vcpu, memory_mib, name`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LabelRow])
	if out == nil {
		out = []LabelRow{}
	}
	return out, err
}

// LabelSet membangun Set pencocok dari isi tabel.
func (s *Store) LabelSet(ctx context.Context) (*labels.Set, error) {
	rows, err := s.Labels(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]labels.Size, len(rows))
	off := map[string]bool{}
	for _, r := range rows {
		m[r.Name] = r.size()
		if !r.Enabled {
			off[r.Name] = true // hanya tenant milik admin yang dilayani (queueJob)
		}
	}
	set, err := labels.New(m)
	if err != nil {
		return nil, err
	}
	return set.WithOff(off), nil
}

// SeedLabels mengisi tabel dari file hanya bila masih kosong (pemasangan baru atau upgrade).
func (s *Store) SeedLabels(ctx context.Context, m map[string]labels.Size) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE labels IN EXCLUSIVE MODE`); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM labels`).Scan(&n); err != nil || n > 0 {
			return err
		}
		for name, sz := range m {
			if _, err := tx.Exec(ctx, `INSERT INTO labels (name, vcpu, memory_mib, disk_gib, image) VALUES ($1, $2, $3, $4, $5)`, name, sz.VCPU, sz.MemoryMiB, sz.DiskGiB, sz.Image); err != nil {
				return err
			}
		}
		return nil
	})
}

func labelErr(err error, name string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return fmt.Errorf("%w: label %q sudah ada", ErrConflict, name)
	}
	return err
}

func (s *Store) CreateLabel(ctx context.Context, r LabelRow) error {
	if err := labels.Validate(r.Name, r.size()); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidValue, err)
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO labels (name, vcpu, memory_mib, disk_gib, enabled, image) VALUES ($1, $2, $3, $4, $5, coalesce(nullif($6, ''), 'linux-x64'))`, r.Name, r.VCPU, r.MemoryMiB, r.DiskGiB, r.Enabled, r.Image)
	return labelErr(err, r.Name)
}

// UpdateLabel mengubah ukuran, image, dan/atau nama label old. Job yang sudah antre tetap memakai ukuran dan image lamanya.
func (s *Store) UpdateLabel(ctx context.Context, old string, r LabelRow) error {
	if err := labels.Validate(r.Name, r.size()); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidValue, err)
	}
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE labels IN EXCLUSIVE MODE`); err != nil {
			return err
		}
		if !r.Enabled {
			if err := otherEnabled(ctx, tx, old); err != nil {
				return err
			}
		}
		tag, err := tx.Exec(ctx, `UPDATE labels SET name = $2, vcpu = $3, memory_mib = $4, disk_gib = $5, enabled = $6, image = coalesce(nullif($7, ''), image) WHERE name = $1`, old, r.Name, r.VCPU, r.MemoryMiB, r.DiskGiB, r.Enabled, r.Image)
		if err != nil {
			return labelErr(err, r.Name)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// otherEnabled menolak perubahan yang meninggalkan sistem tanpa label aktif selain name.
func otherEnabled(ctx context.Context, tx pgx.Tx, name string) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM labels WHERE enabled AND name <> $1`, name).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("%w: harus tersisa minimal satu label aktif", ErrConflict)
	}
	return nil
}

// DeleteLabel menolak menghapus label terakhir: tanpa label tidak ada job yang bisa dilayani.
func (s *Store) DeleteLabel(ctx context.Context, name string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `LOCK TABLE labels IN EXCLUSIVE MODE`); err != nil {
			return err
		}
		if err := otherEnabled(ctx, tx, name); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM labels WHERE name = $1`, name)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}
