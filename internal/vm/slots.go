// Package vm adalah Runtime microVM berbasis Firecracker + jailer untuk host agent.
package vm

import (
	"errors"
	"fmt"
	"net/netip"
	"regexp"
	"sync"
)

// idRe membatasi id VM ke format yang dibuat controller ("sr-" atau "sb-" + 16 base32 huruf kecil).
// Id dipakai di path dan nama netns, jadi wajib divalidasi sebelum menyentuh host.
var idRe = regexp.MustCompile(`^s[rb]-[a-z2-7]{16}$`)

func ValidID(id string) bool { return idRe.MatchString(id) }

// Slot adalah sumber daya host unik per VM: uid jailer, CID vsock, subnet /30, nama veth.
type Slot struct {
	Index     int
	UID, GID  int
	CID       uint32
	HostIP    netip.Addr // di veth host, gateway guest
	GuestIP   netip.Addr
	HostIface string // nama veth sisi host (<= 15 karakter)
	MAC       string
}

// Slots mengalokasikan Slot dari pool tetap.
type Slots struct {
	base    netip.Addr // alamat jaringan subnet VM, misal 172.31.0.0
	uidBase int
	max     int

	mu    sync.Mutex
	inUse map[int]string // index -> id VM
}

// NewSlots: subnet harus IPv4 dan cukup besar untuk max /30.
func NewSlots(subnet netip.Prefix, uidBase, max int) (*Slots, error) {
	if !subnet.Addr().Is4() {
		return nil, errors.New("subnet VM harus IPv4")
	}
	if capacity := 1 << (32 - subnet.Bits()) / 4; max > capacity {
		return nil, fmt.Errorf("subnet %s hanya muat %d VM, diminta %d", subnet, capacity, max)
	}
	if uidBase < 1000 {
		return nil, errors.New("uid base terlalu kecil (bentrok dengan user sistem)")
	}
	return &Slots{base: subnet.Masked().Addr(), uidBase: uidBase, max: max, inUse: map[int]string{}}, nil
}

func (s *Slots) slot(i int) Slot {
	b := s.base.As4()
	n := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	n += uint32(i) * 4
	ip := func(v uint32) netip.Addr {
		return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
	}
	g := ip(n + 2).As4()
	return Slot{
		Index: i, UID: s.uidBase + i, GID: s.uidBase + i,
		CID:       uint32(3 + i), // 0-2 dicadangkan vsock
		HostIP:    ip(n + 1),
		GuestIP:   ip(n + 2),
		HostIface: fmt.Sprintf("srh%d", i),
		// Konvensi Firecracker: 06:00 + IP guest.
		MAC: fmt.Sprintf("06:00:%02x:%02x:%02x:%02x", g[0], g[1], g[2], g[3]),
	}
}

// Acquire mengambil slot kosong untuk id.
func (s *Slots) Acquire(id string) (Slot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.max {
		if _, used := s.inUse[i]; !used {
			s.inUse[i] = id
			return s.slot(i), nil
		}
	}
	return Slot{}, errors.New("semua slot VM terpakai")
}

// Lookup mencari slot milik id.
func (s *Slots) Lookup(id string) (Slot, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, v := range s.inUse {
		if v == id {
			return s.slot(i), true
		}
	}
	return Slot{}, false
}

func (s *Slots) Release(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, v := range s.inUse {
		if v == id {
			delete(s.inUse, i)
		}
	}
}
