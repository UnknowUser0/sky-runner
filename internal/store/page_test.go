package store

import "testing"

func TestFleetOf(t *testing.T) {
	img := func(sel bool, v string) []HostImage { return []HostImage{{ID: "linux-x64", Selected: sel, Version: v}} }
	f := fleetOf([]HostRow{
		{ID: "a", Status: "active", VCPU: 8, UsedVCPU: 10, Images: img(true, "v1")}, // kelebihan pakai tidak menjadi sisa negatif
		{ID: "b", Status: "active", VCPU: 8, UsedVCPU: 2, Images: img(true, "v1")},
		{ID: "c", Status: "active", VCPU: 8, Images: img(false, "v1")},
		{ID: "d", Status: "active", VCPU: 8, Upgrading: true, Images: img(true, "v1")},
		{ID: "e", Status: "draining", VCPU: 8, Images: img(true, "v1")},
	}, "")
	if f.Up != 5 || f.Open != 2 || f.NoImage != 1 || f.OpenVCPU != 16 || f.FreeVCPU != 6 || f.VCPU != 40 || f.Stale != 0 || len(f.Images) != 1 || len(f.Top) != 5 {
		t.Fatalf("ringkasan = %+v", f)
	}
}

func TestPageOf(t *testing.T) {
	l := make([]int, 21)
	for i := range l {
		l[i] = i
	}
	for no, want := range map[int][2]int{-1: {1, 10}, 0: {1, 10}, 2: {2, 10}, 3: {3, 1}, 99: {3, 1}} {
		if p := PageOf(l, no, 30); p.No != want[0] || len(p.Items) != want[1] || p.Total != 21 || p.All != 30 {
			t.Fatalf("halaman %d = %+v", no, p)
		}
	}
	if p := PageOf([]int{}, 5, 0); p.No != 1 || p.Items == nil {
		t.Fatalf("kosong = %+v", p)
	}
}
