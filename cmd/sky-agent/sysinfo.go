package main

import (
	"bufio"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"syscall"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/hoststats"
)

// sysInfo mengumpulkan detail mesin untuk ditampilkan di konsol. Tidak ada data
// sensitif: hanya identitas perangkat keras dan OS. Field yang gagal dibaca dikosongkan.
func sysInfo(disks []hoststats.Disk) json.RawMessage {
	hostname, _ := os.Hostname()
	info := map[string]any{
		"hostname":    hostname,
		"os":          osRelease("PRETTY_NAME"),
		"kernel":      firstLine("/proc/sys/kernel/osrelease"),
		"arch":        runtime.GOARCH,
		"cpu_model":   cpuModel(),
		"cpu_threads": runtime.NumCPU(),
		"kvm":         exists("/dev/kvm"),
		"disks":       disks,
	}
	if m, err := memTotalMiB(); err == nil {
		info["memory_total_mib"] = m
	}
	var st syscall.Statfs_t
	if syscall.Statfs(stateDir(), &st) == nil {
		info["disk_total_gib"] = int(st.Blocks * uint64(st.Bsize) >> 30)
		info["disk_free_gib"] = int(st.Bavail * uint64(st.Bsize) >> 30)
	}
	if up := firstLine("/proc/uptime"); up != "" {
		info["uptime_sec"] = strings.Fields(up)[0]
	}
	if u := machineUsage(disks); u != nil {
		info["usage"] = u
	}
	b, _ := json.Marshal(info)
	return b
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func firstLine(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Scan()
	return strings.TrimSpace(sc.Text())
}

func cpuModel() string {
	f, err := os.Open("/proc/cpuinfo")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), ":"); ok && strings.TrimSpace(k) == "model name" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func osRelease(key string) string {
	f, err := os.Open("/etc/os-release")
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), key+"="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return ""
}

// probe adalah kapasitas VM + detail mesin saat ini (dipanggil tiap heartbeat).
func probe() (*agent.Report, error) {
	disks := hostDisks()
	c, err := capacity(disks)
	rep := &agent.Report{Total: c, Disks: map[string]int{}, Info: sysInfo(disks)}
	for _, d := range disks {
		if d.Ready {
			rep.Disks[d.Path] = d.VMGiB
		}
	}
	return rep, err
}
