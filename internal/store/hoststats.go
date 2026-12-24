package store

import (
	"context"
	"errors"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/jackc/pgx/v5"
)

type (
	HostStats  = hoststats.HostStats
	HostVM     = hoststats.HostVM
	HostTotals = hoststats.HostTotals
)

func (s *Store) HostStats(ctx context.Context, hostID string) (*HostStats, error) {
	var h HostStats
	err := s.Pool.QueryRow(ctx, `
		SELECT name, status, agent_version, created_at, last_heartbeat_at, vcpu_total, memory_mib_total, disk_gib_total
		FROM hosts WHERE id = $1`, hostID).
		Scan(&h.Name, &h.Status, &h.AgentVersion, &h.RegisteredAt, &h.LastBeat, &h.Capacity.VCPU, &h.Capacity.MemoryMiB, &h.Capacity.DiskGiB)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `
		SELECT v.id, v.label, v.status, v.vcpu, v.memory_mib, v.disk_gib, coalesce(j.repo_full_name, ''), coalesce(j.id, 0), v.created_at
		FROM vms v
		LEFT JOIN vm_requests r ON r.id = v.request_id
		LEFT JOIN jobs j ON j.id = coalesce(v.job_id, r.job_id)
		WHERE v.host_id = $1 AND v.status NOT IN ('destroyed', 'failed')
		UNION ALL
		SELECT id, 'sandbox', status, vcpu, memory_mib, disk_gib, '', 0, created_at
		FROM machines WHERE id LIKE 'sb-%' AND host_id = $1 AND status NOT IN ('destroyed', 'failed')
		ORDER BY 9`, hostID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	h.Active = []HostVM{}
	for rows.Next() {
		var v HostVM
		var mem, disk int
		if err := rows.Scan(&v.ID, &v.Label, &v.Status, &v.VCPU, &mem, &disk, &v.Repo, &v.JobID, &v.CreatedAt); err != nil {
			return nil, err
		}
		h.Used.VCPU += v.VCPU
		h.Used.MemoryMiB += mem
		h.Used.DiskGiB += disk
		h.Active = append(h.Active, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, w := range []struct {
		since time.Duration
		dst   *HostTotals
	}{{24 * time.Hour, &h.Last24h}, {0, &h.Total}} {
		cutoff := time.Time{}
		if w.since > 0 {
			cutoff = time.Now().Add(-w.since)
		}
		err := s.Pool.QueryRow(ctx, `
			SELECT count(*)::int, count(job_id)::int,
			  count(*) FILTER (WHERE status = 'failed')::int,
			  coalesce(sum(extract(epoch FROM coalesce(stopped_at, now()) - started_at)) FILTER (WHERE started_at IS NOT NULL), 0) / 60,
			  coalesce(avg(extract(epoch FROM booted_at - created_at)) FILTER (WHERE booted_at IS NOT NULL), 0)
			FROM vms WHERE host_id = $1 AND created_at >= $2`, hostID, cutoff).
			Scan(&w.dst.VMs, &w.dst.Jobs, &w.dst.Failed, &w.dst.Minutes, &w.dst.AvgBoot)
		if err != nil {
			return nil, err
		}
	}
	return &h, nil
}
