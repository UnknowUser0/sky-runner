// Package labels membaca config/labels.yaml dan memetakan label runs-on ke ukuran VM.
package labels

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/UnknowUser0/sky-runner/internal/images"
	"gopkg.in/yaml.v3"
)

const Prefix = "sky-runner"

// Size adalah sumber daya satu microVM.
type Size struct {
	VCPU      int `yaml:"vcpu"`
	MemoryMiB int `yaml:"memory_mib"`
	DiskGiB   int `yaml:"disk_gib"`
	// Image VM (lihat internal/images); kosong = images.Default.
	Image string `yaml:"image"`
}

type file struct {
	Labels map[string]Size `yaml:"labels"`
}

// Set adalah daftar label yang valid. Nol nilai tidak dipakai; gunakan Parse/Load.
// off: label nonaktif. Tetap dikenali supaya tenant milik admin bisa memakainya;
// keputusan menolak ada di store karena hanya store yang tahu pemilik tenant.
type Set struct {
	m   map[string]Size
	off map[string]bool
}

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
	return New(f.Labels)
}

var nameRe = regexp.MustCompile(`^` + Prefix + `[a-z0-9-]*$`)

// Validate memeriksa nama (huruf kecil, diawali "sky-runner") dan ukuran satu label.
func Validate(name string, s Size) error {
	if !nameRe.MatchString(name) || len(name) > 64 {
		return fmt.Errorf("nama label harus diawali %q, huruf kecil, angka, atau minus (maks 64 karakter)", Prefix)
	}
	if s.VCPU < 1 || s.VCPU > 64 || s.MemoryMiB < 512 || s.DiskGiB < 5 {
		return fmt.Errorf("ukuran %q tidak valid (vcpu 1-64, memory_mib >= 512, disk_gib >= 5)", name)
	}
	if s.Image != "" && images.Arch(s.Image) == "" {
		return fmt.Errorf("image %q untuk label %q tidak dikenal (pilihan: %s)", s.Image, name, strings.Join(images.All, ", "))
	}
	return nil
}

// New membangun Set dari peta nama ke ukuran dan memvalidasinya.
func New(m map[string]Size) (*Set, error) {
	if len(m) == 0 {
		return nil, fmt.Errorf("labels: tidak ada label")
	}
	for name, s := range m {
		if err := Validate(name, s); err != nil {
			return nil, fmt.Errorf("labels: %w", err)
		}
		if s.Image == "" {
			s.Image = images.Default
			m[name] = s
		}
	}
	return &Set{m: m}, nil
}

// WithOff mengembalikan Set yang sama dengan label off ditandai nonaktif.
func (s *Set) WithOff(off map[string]bool) *Set {
	return &Set{m: s.m, off: off}
}

// Sizes mengembalikan salinan peta nama ke ukuran (untuk mengisi database dari file).
func (s *Set) Sizes() map[string]Size {
	out := make(map[string]Size, len(s.m))
	for k, v := range s.m {
		out[k] = v
	}
	return out
}

// Load membaca dan memvalidasi file.
func Load(path string) (*Set, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("labels: %w", err)
	}
	return Parse(b)
}

// Names mengembalikan nama label aktif terurut (untuk log dan CLI).
func (s *Set) Names() []string {
	out := make([]string, 0, len(s.m))
	for k := range s.m {
		if !s.off[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// Label generik yang boleh menyertai label sky-runner di runs-on. Label arsitektur
// harus cocok dengan image label itu (diperiksa di Match).
var generic = map[string]bool{"self-hosted": true, "linux": true}
var arch = map[string]bool{"x64": true, "arm64": true}

// Decision adalah hasil pencocokan label job.
type Decision struct {
	Ours   bool   // false: bukan job sky-runner, abaikan diam-diam
	Label  string // label sky-runner yang dipilih
	Size   Size
	Reject string // non-kosong: job milik kita tetapi ditolak
	Off    bool   // label dinonaktifkan admin: hanya tenant milik admin yang dilayani
}

// Match memutuskan apakah job dengan label ini dilayani (architecture §8).
func (s *Set) Match(jobLabels []string) Decision {
	var ours, arches, other []string
	for _, l := range jobLabels {
		ll := strings.ToLower(l) // GitHub mencocokkan label case-insensitive
		switch {
		case strings.HasPrefix(ll, Prefix):
			ours = append(ours, ll)
		case generic[ll]:
		case arch[ll]:
			arches = append(arches, ll)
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
			d.Size, d.Off = size, s.off[d.Label]
			for _, a := range arches {
				if a != images.Label(size.Image) {
					d.Reject = fmt.Sprintf("%s memakai image %s, bukan %s", d.Label, images.Label(size.Image), a)
				}
			}
		}
	}
	return d
}

// Holder memegang Set yang bisa diganti tanpa lock di jalur baca.
type Holder struct{ p atomic.Pointer[Set] }

func NewHolder(s *Set) *Holder { h := &Holder{}; h.p.Store(s); return h }
func (h *Holder) Get() *Set    { return h.p.Load() }
func (h *Holder) Set(s *Set)   { h.p.Store(s) }
