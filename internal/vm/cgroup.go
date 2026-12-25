//go:build linux

package vm

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// PrepareCgroup menyiapkan cgroup v2 untuk VM di bawah cgroup service agent.
// Unit systemd memakai Delegate=yes, jadi agent boleh mengatur subtree-nya.
// Aturan cgroup v2 "no internal processes": proses agent dipindah ke leaf
// <service>/agent, VM berada di <service>/vms/<id>. Mengembalikan path vms
// relatif ke /sys/fs/cgroup (untuk --parent-cgroup jailer).
func PrepareCgroup() (string, error) {
	self, err := ownCgroup()
	if err != nil {
		return "", err
	}
	base := filepath.Join("/sys/fs/cgroup", self)
	// Saat restart, agent sudah berada di leaf "agent": naik satu tingkat.
	if filepath.Base(self) == "agent" {
		base = filepath.Dir(base)
		self = filepath.Dir(self)
	}
	leaf := filepath.Join(base, "agent")
	if err := os.MkdirAll(leaf, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(leaf, "cgroup.procs"), []byte(strconv.Itoa(os.Getpid())), 0o644); err != nil {
		return "", fmt.Errorf("pindah ke cgroup leaf (Delegate=yes di unit systemd?): %w", err)
	}
	vms := filepath.Join(base, "vms")
	if err := os.MkdirAll(vms, 0o755); err != nil {
		return "", err
	}
	for _, dir := range []string{base, vms} {
		if err := enableControllers(dir); err != nil {
			return "", err
		}
	}
	// Saat CPU penuh, VM didahulukan sepuluh kali dari agent (bobot bawaan 100), yang sibuk saat mencadangkan
	// sandbox. Gagal pun VM tetap bisa berjalan.
	_ = os.WriteFile(filepath.Join(vms, "cpu.weight"), []byte("1000"), 0o644)
	return strings.TrimPrefix(filepath.Join(self, "vms"), "/"), nil
}

func ownCgroup() (string, error) {
	f, err := os.Open("/proc/self/cgroup")
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// cgroup v2: baris tunggal "0::/system.slice/sky-agent.service"
		if p, ok := strings.CutPrefix(sc.Text(), "0::"); ok {
			return p, nil
		}
	}
	return "", errors.New("cgroup v2 tidak ditemukan di /proc/self/cgroup")
}

func enableControllers(dir string) error {
	avail, err := os.ReadFile(filepath.Join(dir, "cgroup.controllers"))
	if err != nil {
		return err
	}
	var want []string
	for _, c := range []string{"cpu", "memory", "pids", "io"} {
		if strings.Contains(" "+strings.TrimSpace(string(avail))+" ", " "+c+" ") {
			want = append(want, "+"+c)
		}
	}
	if len(want) == 0 {
		return fmt.Errorf("controller cgroup tidak tersedia di %s", dir)
	}
	if err := os.WriteFile(filepath.Join(dir, "cgroup.subtree_control"), []byte(strings.Join(want, " ")), 0o644); err != nil {
		return fmt.Errorf("aktifkan controller di %s: %w", dir, err)
	}
	return nil
}
