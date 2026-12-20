// Package labels membaca config/labels.yaml dan memetakan label runs-on ke ukuran VM.
package labels

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

const Prefix = "sky-runner"

// Size adalah sumber daya satu microVM.
type Size struct {
	VCPU      int `yaml:"vcpu"`
	MemoryMiB int `yaml:"memory_mib"`
	DiskGiB   int `yaml:"disk_gib"`
}

type file struct {
	Labels map[string]Size `yaml:"labels"`
}

// Set adalah daftar label yang valid. Nol nilai tidak dipakai; gunakan Parse/Load.
type Set struct{ m map[string]Size }

// Parse memvalidasi isi labels.yaml.
func Parse(b []byte) (*Set, error) {
	var f file
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true) // typo seperti "memory_gib" harus error, bukan diam-diam 0
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("labels: %w", err)
	}
	if len(f.Labels) == 0 {
		return nil, fmt.Errorf("labels: tidak ada label")
	}
	for name, s := range f.Labels {
		if !strings.HasPrefix(name, Prefix) {
			return nil, fmt.Errorf("labels: %q harus diawali %q", name, Prefix)
		}
		if s.VCPU < 1 || s.VCPU > 64 || s.MemoryMiB < 512 || s.DiskGiB < 5 {
			return nil, fmt.Errorf("labels: ukuran %q tidak valid (vcpu 1-64, memory_mib >= 512, disk_gib >= 5)", name)
		}
	}
	return &Set{m: f.Labels}, nil
}

// Load membaca dan memvalidasi file.
func Load(path string) (*Set, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("labels: %w", err)
	}
	return Parse(b)
}

// Names mengembalikan nama label terurut (untuk log dan CLI).
func (s *Set) Names() []string {
	out := make([]string, 0, len(s.m))
	for k := range s.m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Label generik yang boleh menyertai label sky-runner di runs-on.
var generic = map[string]bool{"self-hosted": true, "linux": true, "x64": true}

// Decision adalah hasil pencocokan label job.
type Decision struct {
	Ours   bool   // false: bukan job sky-runner, abaikan diam-diam
	Label  string // label sky-runner yang dipilih
	Size   Size
	Reject string // non-kosong: job milik kita tetapi ditolak
}

// Match memutuskan apakah job dengan label ini dilayani (architecture §8).
func (s *Set) Match(jobLabels []string) Decision {
	var ours, other []string
	for _, l := range jobLabels {
		ll := strings.ToLower(l) // GitHub mencocokkan label case-insensitive
		switch {
		case strings.HasPrefix(ll, Prefix):
			ours = append(ours, ll)
		case generic[ll]:
		default:
			other = append(other, l)
		}
	}
	if len(ours) == 0 {
		return Decision{}
	}
	d := Decision{Ours: true, Label: ours[0]}
	switch {
	case len(ours) > 1:
		d.Reject = "lebih dari satu label sky-runner: " + strings.Join(ours, ",")
	case len(other) > 0:
		d.Reject = "label tidak didukung: " + strings.Join(other, ",")
	default:
		size, ok := s.m[d.Label]
		if !ok {
			d.Reject = "label tidak dikenal: " + d.Label
		} else {
			d.Size = size
		}
	}
	return d
}

// Holder memegang Set yang bisa diganti saat SIGHUP tanpa lock di jalur baca.
type Holder struct{ p atomic.Pointer[Set] }

func NewHolder(s *Set) *Holder { h := &Holder{}; h.p.Store(s); return h }
func (h *Holder) Get() *Set    { return h.p.Load() }
func (h *Holder) Set(s *Set)   { h.p.Store(s) }
