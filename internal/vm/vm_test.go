package vm

import (
	"net/netip"
	"strings"
	"testing"
)

func TestSlots(t *testing.T) {
	s, err := NewSlots(netip.MustParsePrefix("172.31.0.0/16"), 60000, 3)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := s.Acquire("sr-a")
	b, _ := s.Acquire("sr-b")
	if a.HostIP.String() != "172.31.0.1" || a.GuestIP.String() != "172.31.0.2" || a.CID != 3 || a.UID != 60000 || a.HostIface != "srh0" {
		t.Fatalf("slot a = %+v", a)
	}
	if b.GuestIP.String() != "172.31.0.6" || b.UID != 60001 || b.MAC != "06:00:ac:1f:00:06" {
		t.Fatalf("slot b = %+v", b)
	}
	if _, err := s.Acquire("sr-c"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Acquire("sr-d"); err == nil {
		t.Fatal("slot harus habis")
	}
	s.Release("sr-b")
	d, err := s.Acquire("sr-d")
	if err != nil || d.Index != 1 {
		t.Fatalf("slot dipakai ulang = %+v %v", d, err)
	}
	if got, ok := s.Lookup("sr-d"); !ok || got.Index != 1 {
		t.Fatal("lookup")
	}
	if _, err := NewSlots(netip.MustParsePrefix("172.31.0.0/28"), 60000, 5); err == nil {
		t.Fatal("subnet /28 hanya muat 4 VM")
	}
}

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{
		"sr-abcdefghijklmnop": true, "sb-abcdefghijklmnop": true, "sx-abcdefghijklmnop": false, "sr-abc": false, "sr-../../etc/passwdx": false,
		"SR-abcdefghijklmnop": false, "sr-abcdefghijklmno1": false, "": false,
	} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) != %v", id, want)
		}
	}
}

func TestRenderFirewall(t *testing.T) {
	out, err := RenderFirewall(FirewallConfig{
		Uplink: "eno1", Subnet: netip.MustParsePrefix("172.31.0.0/16"),
		Deny: []string{"203.0.113.7"}, Allow: []string{"10.20.0.0/16"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"169.254.0.0/16", "10.0.0.0/8", "203.0.113.7/32", "172.31.0.0/16",
		`iifname "srh*" drop`, `oifname != "eno1" drop`, "ip daddr @allow4 accept",
		`iifname @sandboxes tcp dport 25 drop`, "ip saddr 172.31.0.0/16 oifname \"eno1\" masquerade", "meta nfproto ipv6 drop",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("ruleset tidak memuat %q", want)
		}
	}
	// Pengecualian admin (allow) tidak membuka SMTP untuk sandbox.
	if strings.Index(out, "@sandboxes tcp dport 25") > strings.Index(out, "@allow4 accept") {
		t.Error("blokir SMTP harus sebelum allow")
	}
	job, box := Slot{HostIface: "srh1"}, Slot{HostIface: "srh2"}
	if strings.Contains(addVMRule(job, false), "sandboxes") || !strings.Contains(addVMRule(box, true), `sandboxes { "srh2" }`) || !strings.Contains(delVMRule(box, true), `delete element inet sky_runner sandboxes { "srh2" }`) {
		t.Error("hanya sandbox yang masuk daftar blokir SMTP")
	}
	// Allow harus dievaluasi sebelum deny supaya pengecualian berlaku.
	if strings.Index(out, "@allow4 accept") > strings.Index(out, "@deny4 drop") {
		t.Error("allow harus sebelum deny")
	}
	for _, bad := range []FirewallConfig{
		{Uplink: `eth0" accept; #`, Subnet: netip.MustParsePrefix("172.31.0.0/16")},
		{Uplink: "eth0", Subnet: netip.MustParsePrefix("172.31.0.0/16"), Deny: []string{"bukan-cidr"}},
		{Uplink: "eth0", Subnet: netip.MustParsePrefix("172.31.0.0/16"), Allow: []string{"2001:db8::/32"}},
	} {
		if _, err := RenderFirewall(bad); err == nil {
			t.Errorf("seharusnya ditolak: %+v", bad)
		}
	}
	noAllow, _ := RenderFirewall(FirewallConfig{Uplink: "eth0", Subnet: netip.MustParsePrefix("172.31.0.0/16")})
	if strings.Contains(noAllow, "allow4") {
		t.Error("set allow4 tidak boleh dibuat bila kosong (nft menolak set kosong dengan elements = {})")
	}
}
