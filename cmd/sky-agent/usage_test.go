package main

import (
	"strings"
	"testing"
	"time"
)

func TestUsageBetween(t *testing.T) {
	const mem = "MemTotal: 1000 kB\nMemFree: 10 kB\nMemAvailable: 400 kB\n"
	net := "Inter-| Receive | Transmit\n face |bytes packets\n  eth0:%A 0 0 0 0 0 0 0 %B 0\n veth1: 999999 0 0 0 0 0 0 0 999999 0\n"
	parse := func(stat, disk, rx, tx, phys string) counters {
		return parseCounters(stat, mem, disk, strings.NewReplacer("%A", rx, "%B", tx).Replace(net),
			func(d string) bool { return d == "sda" }, func(n string) bool { return n == phys }, "eth0")
	}
	disk := func(r, w string) string {
		return "8 0 sda 1 0 " + r + " 0 1 0 " + w + " 0 0 0 0\n8 1 sda1 1 0 7777 0 1 0 7777 0 0 0 0\n253 0 dm-0 1 0 7777 0 1 0 7777 0 0 0 0\n"
	}
	// 100 tik: 30 sibuk, 60 idle, 10 iowait. guest (kolom ke-9) tidak dihitung dua kali.
	a := parse("cpu 10 0 0 100 0 0 0 0 5 0\ncpu0 1\n", disk("10", "20"), "1000", "500", "eth0")
	b := parse("cpu 30 0 10 160 10 0 0 0 9 0\ncpu0 1\n", disk("12", "24"), "4000", "700", "eth0")
	b.at = a.at.Add(10 * time.Second)
	u := usageBetween(a, b)
	if u.Seconds != 10 || u.CPU != 30 || u.Memory != 60 || u.ReadBytes != 1024 || u.WriteBytes != 2048 || u.RxBytes != 3000 || u.TxBytes != 200 {
		t.Fatalf("%+v", u)
	}
	if u := usageBetween(b, a); u.RxBytes != 0 || u.CPU != 0 {
		t.Fatalf("angka mundur: %+v", u)
	}
	if c := parse("", "", "8", "9", "tidak ada"); c.rx != 8 || c.tx != 9 {
		t.Fatalf("uplink: %+v", c)
	}
}
