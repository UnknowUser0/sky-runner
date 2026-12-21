package store

import (
	"context"
	"fmt"
	"time"
)

// StatsRange: rentang grafik dan lebar bucket-nya.
var statsRanges = map[string]struct {
	Dur  time.Duration
	Step time.Duration
}{
	"24h": {24 * time.Hour, time.Hour},
	"7d":  {7 * 24 * time.Hour, 6 * time.Hour},
	"30d": {30 * 24 * time.Hour, 24 * time.Hour},
}

type JobBucket struct {
	T         time.Time `json:"t"`
	Succeeded int       `json:"succeeded"`
	Failed    int       `json:"failed"`
	Rejected  int       `json:"rejected"`
	Other     int       `json:"other"` // antre, berjalan, dibatalkan
}

type VMBucket struct {
	T       time.Time `json:"t"`
	VMs     int       `json:"vms"`  // VM yang aktif sebagian atau seluruh bucket
	VCPU    int       `json:"vcpu"` // total vCPU VM tersebut
	BootSec float64   `json:"boot_sec"`
	Failed  int       `json:"failed"`
}

type TopTenant struct {
	Login   string  `json:"login"`
	Jobs    int     `json:"jobs"`
	Failed  int     `json:"failed"`
	Minutes float64 `json:"minutes"`
}

type TopRepo struct {
	Repo   string `json:"repo"`
	Jobs   int    `json:"jobs"`
	Failed int    `json:"failed"`
}

type Stats struct {
	Range      string      `json:"range"`
	StepSec    int         `json:"step_sec"`
	Jobs       []JobBucket `json:"jobs"`
	VMs        []VMBucket  `json:"vms"`
	TopTenants []TopTenant `json:"top_tenants"`
	TopRepos   []TopRepo   `json:"top_repos"`
	Totals     struct {
		Jobs     int     `json:"jobs"`
		Failed   int     `json:"failed"`
		Rejected int     `json:"rejected"`
		Minutes  float64 `json:"minutes"`
		AvgBoot  float64 `json:"avg_boot_sec"`
		AvgWait  float64 `json:"avg_wait_sec"` // antre sampai VM dibuat
	} `json:"totals"`
}

// Stats menghitung deret waktu dan peringkat untuk dashboard admin.
func (s *Store) Stats(ctx context.Context, rng string) (*Stats, error) {
	r, ok := statsRanges[rng]
	if !ok {
		return nil, fmt.Errorf("%w: rentang %q", ErrInvalidValue, rng)
	}
	end := time.Now().UTC().Truncate(r.Step).Add(r.Step)
	start := end.Add(-r.Dur)
	st := &Stats{Range: rng, StepSec: int(r.Step.Seconds())}
	step := fmt.Sprintf("%d seconds", st.StepSec)

	rows, err := s.Pool.Query(ctx, `
		WITH b AS (SELECT generate_series($1::timestamptz, $2::timestamptz - $3::interval, $3::interval) AS t)
		SELECT b.t,
		  count(*) FILTER (WHERE j.status = 'completed' AND coalesce(j.conclusion, '') IN ('success', 'skipped', 'neutral'))::int,
		  count(*) FILTER (WHERE j.status = 'completed' AND coalesce(j.conclusion, '') IN ('failure', 'timed_out', 'startup_failure'))::int,
		  count(*) FILTER (WHERE j.status = 'rejected')::int,
		  count(j.id) FILTER (WHERE NOT (j.status = 'rejected' OR (j.status = 'completed' AND coalesce(j.conclusion, '') IN ('success', 'skipped', 'neutral', 'failure', 'timed_out', 'startup_failure'))))::int
		FROM b LEFT JOIN jobs j ON j.queued_at >= b.t AND j.queued_at < b.t + $3::interval
		GROUP BY b.t ORDER BY b.t`, start, end, step)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x JobBucket
		if err := rows.Scan(&x.T, &x.Succeeded, &x.Failed, &x.Rejected, &x.Other); err != nil {
			rows.Close()
			return nil, err
		}
		st.Jobs = append(st.Jobs, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.Pool.Query(ctx, `
		WITH b AS (SELECT generate_series($1::timestamptz, $2::timestamptz - $3::interval, $3::interval) AS t)
		SELECT b.t, count(v.id)::int, coalesce(sum(v.vcpu), 0)::int,
		  coalesce(avg(extract(epoch FROM v.booted_at - v.created_at)) FILTER (WHERE v.created_at >= b.t AND v.created_at < b.t + $3::interval), 0)::float8,
		  count(v.id) FILTER (WHERE v.failure_reason IS NOT NULL AND v.created_at >= b.t AND v.created_at < b.t + $3::interval)::int
		FROM b LEFT JOIN vms v ON v.created_at < b.t + $3::interval AND coalesce(v.destroyed_at, v.stopped_at, now()) >= b.t
		GROUP BY b.t ORDER BY b.t`, start, end, step)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x VMBucket
		if err := rows.Scan(&x.T, &x.VMs, &x.VCPU, &x.BootSec, &x.Failed); err != nil {
			rows.Close()
			return nil, err
		}
		st.VMs = append(st.VMs, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.Pool.Query(ctx, `
		SELECT t.account_login, count(j.id)::int,
		  count(j.id) FILTER (WHERE j.conclusion IN ('failure', 'timed_out', 'startup_failure'))::int,
		  coalesce((SELECT sum(extract(epoch FROM coalesce(v.stopped_at, now()) - v.started_at)) / 60 FROM vms v
		    WHERE v.installation_id = t.installation_id AND v.started_at >= $1), 0)::float8
		FROM tenants t JOIN jobs j ON j.installation_id = t.installation_id AND j.queued_at >= $1
		GROUP BY t.installation_id, t.account_login ORDER BY 2 DESC LIMIT 8`, start)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x TopTenant
		if err := rows.Scan(&x.Login, &x.Jobs, &x.Failed, &x.Minutes); err != nil {
			rows.Close()
			return nil, err
		}
		st.TopTenants = append(st.TopTenants, x)
	}
	rows.Close()

	rows, err = s.Pool.Query(ctx, `
		SELECT repo_full_name, count(*)::int, count(*) FILTER (WHERE conclusion IN ('failure', 'timed_out', 'startup_failure'))::int
		FROM jobs WHERE queued_at >= $1 GROUP BY 1 ORDER BY 2 DESC LIMIT 8`, start)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x TopRepo
		if err := rows.Scan(&x.Repo, &x.Jobs, &x.Failed); err != nil {
			rows.Close()
			return nil, err
		}
		st.TopRepos = append(st.TopRepos, x)
	}
	rows.Close()

	err = s.Pool.QueryRow(ctx, `
		SELECT (SELECT count(*) FROM jobs WHERE queued_at >= $1 AND status <> 'rejected')::int,
		  (SELECT count(*) FROM jobs WHERE queued_at >= $1 AND conclusion IN ('failure', 'timed_out', 'startup_failure'))::int,
		  (SELECT count(*) FROM jobs WHERE queued_at >= $1 AND status = 'rejected')::int,
		  (SELECT coalesce(sum(extract(epoch FROM coalesce(stopped_at, now()) - started_at)) / 60, 0) FROM vms WHERE started_at >= $1)::float8,
		  (SELECT coalesce(avg(extract(epoch FROM booted_at - created_at)), 0) FROM vms WHERE booted_at IS NOT NULL AND created_at >= $1)::float8,
		  (SELECT coalesce(avg(extract(epoch FROM v.created_at - r.created_at)), 0) FROM vms v JOIN vm_requests r ON r.id = v.request_id WHERE v.created_at >= $1)::float8`, start).
		Scan(&st.Totals.Jobs, &st.Totals.Failed, &st.Totals.Rejected, &st.Totals.Minutes, &st.Totals.AvgBoot, &st.Totals.AvgWait)
	if st.TopTenants == nil {
		st.TopTenants = []TopTenant{}
	}
	if st.TopRepos == nil {
		st.TopRepos = []TopRepo{}
	}
	return st, err
}
