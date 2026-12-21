package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

// Limit adalah satu batas. Enabled=false berarti tanpa batas.
type Limit struct {
	Enabled bool `json:"enabled"`
	Value   int  `json:"value"`
}

// LimitSet memetakan nama limit ke nilainya.
type LimitSet map[string]Limit

// limitDef: nama, nilai awal global, dan batas atas yang masuk akal.
var limitDefs = []struct {
	Key     string
	Default Limit
	Max     int
}{
	{"max_parallel", Limit{true, 4}, 10000},             // VM bersamaan; sisanya menunggu
	{"max_jobs_per_day", Limit{true, 200}, 1000000},     // job per hari (UTC)
	{"max_minutes_per_day", Limit{true, 600}, 10000000}, // menit VM per hari (UTC)
	{"max_job_timeout_minutes", Limit{true, 360}, 4320}, // lama maksimum satu job
	{"max_vcpu", Limit{false, 8}, 256},                  // spesifikasi maksimum satu VM
	{"max_memory_mib", Limit{false, 16384}, 4194304},
	{"max_disk_gib", Limit{false, 100}, 65536},
}

// LimitKeys mengembalikan nama limit yang dikenal, berurutan.
func LimitKeys() []string {
	k := make([]string, len(limitDefs))
	for i, d := range limitDefs {
		k[i] = d.Key
	}
	return k
}

// DefaultLimits adalah limit global bila admin belum mengubah apa pun.
func DefaultLimits() LimitSet {
	s := LimitSet{}
	for _, d := range limitDefs {
		s[d.Key] = d.Default
	}
	return s
}

// adminOwnedSQL: true bila tenant ($1) dimiliki akun admin.
const adminOwnedSQL = `EXISTS (SELECT 1 FROM user_installations ui JOIN users u ON u.id = ui.user_id WHERE ui.installation_id = $1 AND u.role = 'admin')`

// unlimited: semua limit dimatikan (nilai bawaan tetap diisi supaya UI punya angka).
func unlimited() LimitSet {
	s := LimitSet{}
	for _, d := range limitDefs {
		s[d.Key] = Limit{Enabled: false, Value: d.Default.Value}
	}
	return s
}

// Get mengembalikan nilai bila limit aktif.
func (s LimitSet) Get(key string) (int, bool) {
	l, ok := s[key]
	return l.Value, ok && l.Enabled && l.Value > 0
}

// LimitOverride mengubah satu limit pada tenant: mode "inherit" (hapus override),
// "custom" (pakai Value), atau "off" (tanpa batas).
type LimitOverride struct {
	Mode  string `json:"mode"`
	Value int    `json:"value"`
}

func validLimit(key string, enabled bool, value int) error {
	for _, d := range limitDefs {
		if d.Key != key {
			continue
		}
		if enabled && (value < 1 || value > d.Max) {
			return fmt.Errorf("%w: %s harus 1..%d", ErrInvalidValue, key, d.Max)
		}
		return nil
	}
	return fmt.Errorf("%w: limit %q tidak dikenal", ErrInvalidValue, key)
}

// Effective menggabungkan limit global dengan override tenant.
func Effective(global LimitSet, override LimitSet) LimitSet {
	out := LimitSet{}
	for _, d := range limitDefs {
		l := d.Default
		if g, ok := global[d.Key]; ok {
			l = g
		}
		if o, ok := override[d.Key]; ok {
			l = o
		}
		out[d.Key] = l
	}
	return out
}

const settingLimits = "limits"

// GlobalLimits membaca limit global (default bila belum pernah diatur).
func (s *Store) GlobalLimits(ctx context.Context) (LimitSet, error) {
	raw, err := s.Setting(ctx, settingLimits)
	if err != nil {
		return nil, err
	}
	return parseGlobal(raw), nil
}

func parseGlobal(raw []byte) LimitSet {
	g := LimitSet{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &g)
	}
	return Effective(g, nil)
}

// SetGlobalLimits menyimpan limit global setelah divalidasi.
func (s *Store) SetGlobalLimits(ctx context.Context, in LimitSet) error {
	for k, l := range in {
		if err := validLimit(k, l.Enabled, l.Value); err != nil {
			return err
		}
	}
	cur, err := s.GlobalLimits(ctx)
	if err != nil {
		return err
	}
	for k, l := range in {
		cur[k] = l
	}
	b, _ := json.Marshal(cur)
	return s.PutSettings(ctx, map[string][]byte{settingLimits: b})
}

func parseOverride(raw []byte) LimitSet {
	o := LimitSet{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &o)
	}
	return o
}

// applyOverrides mengubah override tenant; kunci tak dikenal ditolak.
func applyOverrides(cur LimitSet, ch map[string]LimitOverride) (LimitSet, error) {
	keys := make([]string, 0, len(ch))
	for k := range ch {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		o := ch[k]
		switch o.Mode {
		case "inherit":
			delete(cur, k)
		case "off":
			if err := validLimit(k, false, 0); err != nil {
				return nil, err
			}
			cur[k] = Limit{Enabled: false}
		case "custom":
			if err := validLimit(k, true, o.Value); err != nil {
				return nil, err
			}
			cur[k] = Limit{Enabled: true, Value: o.Value}
		default:
			return nil, fmt.Errorf("%w: mode %q", ErrInvalidValue, o.Mode)
		}
	}
	return cur, nil
}
