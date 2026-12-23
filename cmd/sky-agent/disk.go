package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/UnknowUser0/sky-runner/internal/vm"
)

// maxDisks menjaga info host tetap di bawah batas ukuran controller.
const maxDisks = 12

// minDiskGiB: filesystem yang lebih kecil (mis. /boot) tidak ditawarkan.
const minDiskGiB = 10

var mirror = &agent.DiskMirror{Main: filepath.Join(stateDir(), "images")}

func mounts() []vm.Mount {
	b, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return []vm.Mount{{}}
	}
	return vm.ParseMounts(string(b), stateDir())
}

func imagesOn(disk string) string { return filepath.Join(vm.StateDirOn(stateDir(), disk), "images") }

// hostDisks: disk utama lebih dulu, lalu disk lain yang ter-mount.
func hostDisks() []hoststats.Disk {
	var out []hoststats.Disk
	for _, m := range mounts() {
		at := m.Path
		if at == "" {
			at = stateDir()
		}
		var st syscall.Statfs_t
		if syscall.Statfs(at, &st) != nil {
			continue
		}
		free := st.Bavail * uint64(st.Bsize)
		d := hoststats.Disk{Path: m.Path, Mount: m.Point, Device: m.Device, Problem: m.Problem,
			SizeGiB: int(st.Blocks * uint64(st.Bsize) >> 30), FreeGiB: int(free >> 30)}
		if m.Path != "" && (d.SizeGiB < minDiskGiB || len(out) == maxDisks) {
			continue
		}
		// Disk VM dibaca sesudah statfs: VM yang baru terhapus di antaranya tidak terhitung dua kali.
		d.VMGiB = max(0, int((free+scratchBytes(vm.StateDirOn(stateDir(), m.Path)))>>30)-envInt("SKY_RESERVED_DISK_GIB", 10))
		switch {
		case m.Path == "":
			d.Ready = true
		case d.Problem == "":
			d.Ready = mirror.Ready(imagesOn(m.Path))
			if e := mirror.Err(imagesOn(m.Path)); e != "" {
				d.Problem = "Menyalin image gagal: " + e
			}
		}
		out = append(out, d)
	}
	return out
}

// prepareDisks menyalin image ke disk yang dipilih admin, dan menghapusnya dari yang tidak.
func prepareDisks(selected []string) (dirs, want []string) {
	for _, m := range mounts() {
		if m.Path != "" && m.Problem == "" {
			dirs = append(dirs, imagesOn(m.Path))
		}
	}
	for _, p := range selected {
		if p != "" {
			want = append(want, imagesOn(p))
		}
	}
	return dirs, want
}

func disk(args []string) error {
	switch {
	case len(args) == 1 && args[0] == "list":
		return diskList()
	case len(args) == 2 && args[0] == "add":
		return diskAdd(args[1])
	}
	return errors.New("pemakaian: sky-agent disk list, atau sky-agent disk add /dev/sdX")
}

func diskList() error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "DISK\tMOUNT\tUKURAN\tKOSONG\tUNTUK VM\tKEADAAN")
	for _, d := range hostDisks() {
		state := "belum dipakai VM"
		switch {
		case d.Path == "":
			state = "disk utama"
		case d.Problem != "":
			state = d.Problem
		case d.Ready:
			state = "siap"
		}
		fmt.Fprintf(w, "%s\t%s\t%d GiB\t%d GiB\t%d GiB\t%s\n", d.Device, d.Mount, d.SizeGiB, d.FreeGiB, d.VMGiB, state)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	fmt.Println("\nDisk yang dipakai VM dipilih di konsol, di halaman host ini.")
	return nil
}

type blockDevice struct {
	Path       string        `json:"path"`
	Type       string        `json:"type"`
	Size       uint64        `json:"size"`
	Model      string        `json:"model"`
	FSType     string        `json:"fstype"`
	Mountpoint string        `json:"mountpoint"`
	Children   []blockDevice `json:"children"`
}

// emptyDevice menolak apa pun yang terlihat berisi atau sedang dipakai.
func emptyDevice(b blockDevice, signatures string, head []byte) error {
	switch {
	case b.Type != "disk" && b.Type != "part" && b.Type != "loop":
		return fmt.Errorf("%s bukan disk atau partisi (jenisnya %q)", b.Path, b.Type)
	case b.Mountpoint != "":
		return fmt.Errorf("%s sedang dipakai di %s; disk yang sudah di-mount cukup dipilih di konsol", b.Path, b.Mountpoint)
	case len(b.Children) > 0:
		return fmt.Errorf("%s sudah punya partisi, atau dipakai LVM/RAID", b.Path)
	case b.FSType != "" || strings.TrimSpace(signatures) != "":
		return fmt.Errorf("%s sudah berisi data (%s); mount sendiri lalu pilih di konsol, atau kosongkan dulu dengan wipefs", b.Path, strings.TrimSpace(b.FSType+" "+signatures))
	case b.Size < (minDiskGiB+1)<<30:
		return fmt.Errorf("%s terlalu kecil: butuh lebih dari %d GiB", b.Path, minDiskGiB)
	case len(bytes.Trim(head, "\x00")) > 0:
		return fmt.Errorf("awal %s tidak kosong, mungkin masih berisi data. Bila yakin tidak: dd if=/dev/zero of=%s bs=1M count=1", b.Path, b.Path)
	}
	return nil
}

func inspectDevice(dev string) (blockDevice, error) {
	raw, err := exec.Command("lsblk", "-J", "-b", "-o", "PATH,TYPE,SIZE,MODEL,FSTYPE,MOUNTPOINT", "--", dev).Output()
	if err != nil {
		return blockDevice{}, fmt.Errorf("membaca %s: %w", dev, err)
	}
	var l struct {
		Blockdevices []blockDevice `json:"blockdevices"`
	}
	if err := json.Unmarshal(raw, &l); err != nil || len(l.Blockdevices) != 1 {
		return blockDevice{}, fmt.Errorf("jawaban lsblk untuk %s tidak dikenal", dev)
	}
	b := l.Blockdevices[0]
	sig, err := exec.Command("wipefs", "-n", "--noheadings", "-o", "TYPE", "--", dev).Output()
	if err != nil {
		return b, fmt.Errorf("memeriksa isi %s: %w", dev, err)
	}
	// O_EXCL pada block device: kernel menolak bila masih dipegang mount, swap, LVM, atau RAID.
	f, err := os.OpenFile(dev, os.O_RDONLY|syscall.O_EXCL, 0)
	if err != nil {
		if e := emptyDevice(b, string(sig), nil); e != nil {
			return b, e
		}
		return b, fmt.Errorf("%s sedang dipakai: %w", dev, err)
	}
	defer f.Close()
	head := make([]byte, 1<<20)
	if _, err := io.ReadFull(f, head); err != nil {
		return b, fmt.Errorf("membaca %s: %w", dev, err)
	}
	return b, emptyDevice(b, string(sig), head)
}

// diskAdd memformat disk kosong, me-mount-nya, dan mencatatnya di fstab.
func diskAdd(dev string) error {
	if os.Geteuid() != 0 {
		return errors.New("jalankan sebagai root: sudo sky-agent disk add " + dev)
	}
	dev, err := filepath.EvalSymlinks(dev) // mis. /dev/disk/by-id/...
	if err != nil {
		return err
	}
	b, err := inspectDevice(dev)
	if err != nil {
		return err
	}
	fmt.Printf("%s, %d GiB %s\nDisk ini akan DIFORMAT (ext4). Semua isinya hilang permanen.\nKetik %s untuk melanjutkan: ", dev, b.Size>>30, b.Model, dev)
	ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	if strings.TrimSpace(ans) != dev {
		return errors.New("dibatalkan")
	}
	if _, err := inspectDevice(dev); err != nil { // bisa berubah selama menunggu jawaban
		return err
	}
	raw, err := os.ReadFile("/proc/sys/kernel/random/uuid")
	if err != nil {
		return err
	}
	uuid := strings.TrimSpace(string(raw))
	point := "/mnt/sky-" + uuid[:8]
	for _, c := range [][]string{
		{"mkfs.ext4", "-q", "-m", "1", "-L", "sky-vms", "-U", uuid, dev},
		{"mkdir", "-p", point},
		{"mount", "-t", "ext4", dev, point},
	} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w: %s", strings.Join(c, " "), err, strings.TrimSpace(string(out)))
		}
	}
	// nofail: mesin tetap menyala walau disk ini dicabut.
	line := fmt.Sprintf("\nUUID=%s %s ext4 defaults,nofail 0 2 # sky-agent disk add\n", uuid, point)
	f, err := os.OpenFile("/etc/fstab", os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err == nil {
		_, err = f.WriteString(line)
		err = errors.Join(err, f.Close())
	}
	if err != nil {
		return fmt.Errorf("disk sudah di-mount di %s, tetapi /etc/fstab gagal ditulis (%w). Tambahkan sendiri supaya tetap ter-mount setelah reboot:%s", point, err, line)
	}
	fmt.Printf("%s siap di %s, dan di-mount otomatis setelah reboot.\nPilih disk ini di konsol, di halaman host ini, supaya VM memakainya.\nBila belum muncul di sana setelah semenit (biasa di WSL), jalankan: sudo sky-agent restart (menghentikan VM yang berjalan).\n", dev, point)
	return nil
}
