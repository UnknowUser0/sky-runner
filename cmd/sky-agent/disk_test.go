package main

import "testing"

func TestEmptyDevice(t *testing.T) {
	ok := blockDevice{Path: "/dev/sdb", Type: "disk", Size: 100 << 30}
	if err := emptyDevice(ok, "", make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	with := func(f func(*blockDevice)) blockDevice { b := ok; f(&b); return b }
	for name, c := range map[string]struct {
		b    blockDevice
		sig  string
		head []byte
	}{
		"ter-mount":      {b: with(func(b *blockDevice) { b.Mountpoint = "/data" })},
		"berpartisi":     {b: with(func(b *blockDevice) { b.Children = []blockDevice{{Path: "/dev/sdb1"}} })},
		"ada filesystem": {b: with(func(b *blockDevice) { b.FSType = "xfs" })},
		"ada tabel":      {b: ok, sig: "gpt\n"},
		"data mentah":    {b: ok, head: []byte{0, 0, 7}},
		"terlalu kecil":  {b: with(func(b *blockDevice) { b.Size = 5 << 30 })},
		"bukan disk":     {b: with(func(b *blockDevice) { b.Type = "rom" })},
	} {
		if emptyDevice(c.b, c.sig, c.head) == nil {
			t.Errorf("%s: harus ditolak", name)
		}
	}
}
