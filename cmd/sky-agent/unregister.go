package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/vm"
)

// Jalur yang dibuat installer (scripts/install-agent.sh).
var purgePaths = []string{
	"/etc/sky-runner",
	"/etc/systemd/system/sky-agent.service",
	"/etc/tmpfiles.d/sky-runner.conf",
	"/usr/local/share/bash-completion/completions/sky-agent",
}

// unregister melepas host ini: menghentikan service, memberi tahu controller
// (host dicabut), lalu menghapus kredensial lokal. --purge juga menghapus data dan binary.
func unregister(args []string) error {
	fs := flag.NewFlagSet("unregister", flag.ContinueOnError)
	purge := fs.Bool("purge", false, "hapus juga data agent (base image, log), konfigurasi, unit systemd, dan binary")
	yes := fs.Bool("yes", false, "jangan minta konfirmasi")
	force := fs.Bool("force", false, "tetap bersihkan lokal walau controller tidak bisa dihubungi")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("jalankan sebagai root: sudo sky-agent unregister")
	}
	var cred credentials
	raw, err := os.ReadFile(credPath())
	switch {
	case err == nil:
		if err := json.Unmarshal(raw, &cred); err != nil {
			return fmt.Errorf("kredensial rusak (%w); pakai --force untuk bersih-bersih lokal", err)
		}
	case errors.Is(err, os.ErrNotExist):
		fmt.Println("host ini belum terdaftar; hanya membersihkan service lokal.")
	default:
		return err
	}
	if !*yes {
		what := "melepas host ini dari controller dan mematikan service sky-agent"
		if *purge {
			what += ", lalu MENGHAPUS data, konfigurasi, dan binary sky-agent"
		}
		fmt.Printf("Ini akan %s.\nVM yang sedang berjalan dihentikan. Lanjutkan? [y/N] ", what)
		ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "ya" {
			return errors.New("dibatalkan")
		}
	}

	// 1. Hentikan service dulu: agent mengirim goodbye dan membersihkan VM-nya sendiri.
	systemctl("disable", "--now", "sky-agent")

	// 2. Beri tahu controller selagi token masih berlaku.
	if cred.HostToken != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := agent.NewHTTPClient(cred.ControllerURL, cred.HostToken).Deregister(ctx)
		cancel()
		switch {
		case err == nil:
			fmt.Println("controller: host dicabut.")
		case *force:
			fmt.Fprintf(os.Stderr, "peringatan: controller tidak bisa dihubungi (%v). Cabut host %s dari konsol web secara manual.\n", err, cred.HostID)
		default:
			return fmt.Errorf("controller menolak atau tidak terjangkau: %w\nService sudah dimatikan dan kredensial masih ada. Coba lagi, atau pakai --force untuk bersih-bersih lokal saja", err)
		}
	}

	// 3. Hapus kredensial lokal.
	if err := os.Remove(credPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	fmt.Println("service dimatikan, kredensial lokal dihapus.")

	if !*purge {
		fmt.Println("Data agent (base image, log) dibiarkan. Tambahkan --purge untuk menghapus semuanya.")
		return nil
	}
	paths := append([]string{stateDir()}, purgePaths...)
	for _, m := range mounts() {
		if dir := vm.StateDirOn(stateDir(), m.Path); m.Path != "" && exists(dir) {
			paths = append(paths, dir) // hanya folder milik agent; disknya tetap ter-mount
		}
	}
	paths = append(paths, "/usr/local/bin/firecracker", "/usr/local/bin/jailer")
	if exe, err := os.Executable(); err == nil {
		paths = append(paths, exe) // biner sendiri; di Linux aman dihapus saat berjalan
	}
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			fmt.Fprintf(os.Stderr, "peringatan: gagal menghapus %s: %v\n", p, err)
			continue
		}
		fmt.Println("dihapus:", p)
	}
	systemctl("daemon-reload")
	fmt.Println("selesai. Aturan jaringan VM hilang saat reboot berikutnya.")
	return nil
}

// systemctl dijalankan sebisanya: mesin tanpa systemd tetap bisa dibersihkan.
func systemctl(args ...string) {
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "peringatan: systemctl %s: %v %s\n", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
}
