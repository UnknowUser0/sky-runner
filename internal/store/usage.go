package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
)

// addUsage menambahkan info.usage dari heartbeat ke menit yang sedang berjalan. Agent lama tidak mengirimnya, dan
// angka yang tidak masuk akal diabaikan.
func addUsage(ctx context.Context, tx pgx.Tx, hostID string, info json.RawMessage) error {
	var in struct {
		Usage *hoststats.Usage `json:"usage"`
	}
	if json.Unmarshal(info, &in) != nil || in.Usage == nil {
		return nil
	}
	u := in.Usage
	const maxBytes = 1 << 50 // 1 PiB dalam satu laporan: jumlahnya tidak bisa meluap
	if u.Seconds <= 0 || u.Seconds > 3600 || max(u.ReadBytes, u.WriteBytes, u.RxBytes, u.TxBytes) > maxBytes {
		return nil
	}
	for _, p := range []float64{u.CPU, u.Memory, u.Disk} {
		if p < 0 || p > 100 {
			return nil
		}
	}
	_, err := tx.Exec(ctx, `INSERT INTO host_usage AS h (host_id, t, n, sec, cpu, mem, disk, read_bytes, write_bytes, rx_bytes, tx_bytes)
		VALUES ($1, date_trunc('minute', now()), 1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (host_id, t) DO UPDATE SET n = h.n + 1, sec = h.sec + excluded.sec, cpu = h.cpu + excluded.cpu, mem = h.mem + excluded.mem,
		  disk = h.disk + excluded.disk, read_bytes = h.read_bytes + excluded.read_bytes, write_bytes = h.write_bytes + excluded.write_bytes,
		  rx_bytes = h.rx_bytes + excluded.rx_bytes, tx_bytes = h.tx_bytes + excluded.tx_bytes`,
		hostID, u.Seconds, u.CPU, u.Memory, u.Disk, int64(u.ReadBytes), int64(u.WriteBytes), int64(u.RxBytes), int64(u.TxBytes))
	return err
}

// UsagePoint: rata-rata satu bucket. Persen untuk cpu, mem, dan disk; byte per detik untuk sisanya. nil = host tidak
// melapor selama itu.
type UsagePoint struct {
	T     time.Time `json:"t"`
	CPU   *float64  `json:"cpu"`
	Mem   *float64  `json:"mem"`
	Disk  *float64  `json:"disk"`
	Read  *float64  `json:"read"`
	Write *float64  `json:"write"`
	Rx    *float64  `json:"rx"`
	Tx    *float64  `json:"tx"`
}

type HostUsage struct {
	StepSec int          `json:"step_sec"`
	Points  []UsagePoint `json:"points"`
	// Now: menit terakhir yang dilaporkan, nil bila lebih lama dari tiga menit.
	Now     *UsagePoint `json:"now"`
	RxTotal int64       `json:"rx_total"` // byte selama rentang ini
	TxTotal int64       `json:"tx_total"`
}

var usageRanges = map[string]struct{ Dur, Step time.Duration }{
	"1h":  {time.Hour, time.Minute},
	"24h": {24 * time.Hour, 15 * time.Minute},
	"7d":  {7 * 24 * time.Hour, 2 * time.Hour},
}

const usageCols = `sum(u.cpu) / sum(u.n), sum(u.mem) / sum(u.n), sum(u.disk) / sum(u.n),
	(sum(u.read_bytes) / sum(u.sec))::float8, (sum(u.write_bytes) / sum(u.sec))::float8, (sum(u.rx_bytes) / sum(u.sec))::float8, (sum(u.tx_bytes) / sum(u.sec))::float8`

// HostUsage: riwayat pemakaian mesin satu host untuk grafik.
func (s *Store) HostUsage(ctx context.Context, id, rng string) (*HostUsage, error) {
	r, ok := usageRanges[rng]
	if !ok {
		return nil, fmt.Errorf("%w: rentang %q", ErrInvalidValue, rng)
	}
	end := time.Now().UTC().Truncate(r.Step).Add(r.Step)
	start, step := end.Add(-r.Dur), fmt.Sprintf("%d seconds", int(r.Step.Seconds()))
	out := &HostUsage{StepSec: int(r.Step.Seconds())}
	var found bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM hosts WHERE id = $1),
		  coalesce(sum(rx_bytes), 0)::bigint, coalesce(sum(tx_bytes), 0)::bigint FROM host_usage WHERE host_id = $1 AND t >= $2`, id, start).
		Scan(&found, &out.RxTotal, &out.TxTotal); err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrNotFound
	}
	rows, err := s.Pool.Query(ctx, `SELECT b.t, `+usageCols+`
		FROM generate_series($2::timestamptz, $3::timestamptz - $4::interval, $4::interval) AS b(t)
		LEFT JOIN host_usage u ON u.host_id = $1 AND u.t >= b.t AND u.t < b.t + $4::interval
		GROUP BY b.t ORDER BY b.t`, id, start, end, step)
	if err != nil {
		return nil, err
	}
	if out.Points, err = pgx.CollectRows(rows, pgx.RowToStructByPos[UsagePoint]); err != nil {
		return nil, err
	}
	rows, err = s.Pool.Query(ctx, `SELECT u.t, `+usageCols+` FROM host_usage u
		WHERE u.host_id = $1 AND u.t > now() - interval '3 minutes' GROUP BY u.t ORDER BY u.t DESC LIMIT 1`, id)
	if err != nil {
		return nil, err
	}
	now, err := pgx.CollectRows(rows, pgx.RowToStructByPos[UsagePoint])
	if len(now) > 0 {
		out.Now = &now[0]
	}
	return out, err
}
