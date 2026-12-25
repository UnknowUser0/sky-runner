package main

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/hoststats"
)

// counters: angka kumulatif kernel sejak mesin menyala.
type counters struct {
	at                     time.Time
	cpuBusy, cpuTotal      uint64
	read, write, rx, tx    uint64
	memTotal, memAvailable uint64
}

// lastCounters: bacaan heartbeat sebelumnya. Hanya disentuh probe, yang dipanggil satu goroutine.
var lastCounters counters

// machineUsage: pemakaian mesin sejak panggilan sebelumnya; nil pada panggilan pertama.
func machineUsage(disks []hoststats.Disk) *hoststats.Usage {
	uplink, _ := defaultUplink()
	now := parseCounters(readFile("/proc/stat"), readFile("/proc/meminfo"), readFile("/proc/diskstats"), readFile("/proc/net/dev"),
		func(name string) bool { return exists("/sys/block/" + name + "/device") },
		func(name string) bool { return exists("/sys/class/net/" + name + "/device") }, uplink)
	now.at = time.Now()
	prev := lastCounters
	lastCounters = now
	if prev.at.IsZero() || now.cpuTotal <= prev.cpuTotal || now.memTotal == 0 {
		return nil
	}
	u := usageBetween(prev, now)
	var size, free int
	for _, d := range disks {
		size, free = size+d.SizeGiB, free+d.FreeGiB
	}
	u.Disk = percent(uint64(max(0, size-free)), uint64(size))
	return &u
}

func readFile(p string) string { b, _ := os.ReadFile(p); return string(b) }

func percent(part, whole uint64) float64 {
	if whole == 0 {
		return 0
	}
	return min(100, float64(part)*100/float64(whole))
}

func usageBetween(a, b counters) hoststats.Usage {
	// Angkanya bisa mundur, misalnya saat kartu jaringan dipasang ulang.
	d := func(from, to uint64) uint64 {
		if to < from {
			return 0
		}
		return to - from
	}
	return hoststats.Usage{Seconds: b.at.Sub(a.at).Seconds(),
		CPU:       percent(d(a.cpuBusy, b.cpuBusy), d(a.cpuTotal, b.cpuTotal)),
		Memory:    percent(d(b.memAvailable, b.memTotal), b.memTotal),
		ReadBytes: d(a.read, b.read), WriteBytes: d(a.write, b.write), RxBytes: d(a.rx, b.rx), TxBytes: d(a.tx, b.tx)}
}

// parseCounters membaca isi /proc. Hanya perangkat fisik yang dihitung: partisi, LVM, bridge, dan tap VM membawa
// data yang sama sekali lagi. Tanpa kartu jaringan fisik (misalnya di dalam container), uplink yang dipakai.
func parseCounters(stat, meminfo, diskstats, netdev string, physDisk, physNet func(string) bool, uplink string) (c counters) {
	n := func(s string) uint64 { v, _ := strconv.ParseUint(s, 10, 64); return v }
	line, _, _ := strings.Cut(stat, "\n")
	// cpu user nice system idle iowait irq softirq steal guest guest_nice; guest sudah termasuk di user.
	for i, f := range strings.Fields(line) {
		if i == 0 || i > 8 {
			continue
		}
		c.cpuTotal += n(f)
		if i != 4 && i != 5 {
			c.cpuBusy += n(f)
		}
	}
	for l := range strings.Lines(meminfo) {
		if f := strings.Fields(l); len(f) >= 2 {
			switch f[0] {
			case "MemTotal:":
				c.memTotal = n(f[1])
			case "MemAvailable:":
				c.memAvailable = n(f[1])
			}
		}
	}
	for l := range strings.Lines(diskstats) {
		if f := strings.Fields(l); len(f) >= 10 && physDisk(f[2]) {
			c.read += n(f[5]) * 512 // sektor di sini selalu 512 byte
			c.write += n(f[9]) * 512
		}
	}
	var up [2]uint64
	phys := false
	for l := range strings.Lines(netdev) {
		name, rest, ok := strings.Cut(l, ":")
		f := strings.Fields(rest)
		if !ok || len(f) < 9 {
			continue
		}
		name = strings.TrimSpace(name)
		if physNet(name) {
			phys = true
			c.rx += n(f[0])
			c.tx += n(f[8])
		} else if name == uplink {
			up = [2]uint64{n(f[0]), n(f[8])}
		}
	}
	if !phys {
		c.rx, c.tx = up[0], up[1]
	}
	return c
}
