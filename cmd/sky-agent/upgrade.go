package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const upgradeUnit = "sky-agent-upgrade"

// upgradeCmd menjalankan installer dari control plane, sama dengan perintah upgrade manual:
// binary, Firecracker, dan unit systemd ikut diperbarui, lalu agent di-restart bila ada yang berubah.
func upgradeCmd(controller string) []string {
	args := []string{"bash", "-c", `set -o pipefail; u=$1; shift; curl -fsSL --retry 3 "$u/install/agent.sh" | bash -s -- "$@"`, "sky-agent-upgrade", controller}
	if strings.HasPrefix(controller, "http://") {
		args = append(args, "--allow-http") // sudah diizinkan operator saat register
	}
	return args
}

// selfUpgrade dipanggil Manager saat controller memintanya dan host sudah kosong. Lewat
// systemd-run karena installer me-restart service ini (cgroup-nya ikut dimatikan) dan
// menulis ke /usr/local/bin, yang read-only bagi service.
func selfUpgrade(controller string) func(context.Context) error {
	return func(ctx context.Context) error {
		args := append([]string{"--quiet", "--collect", "--wait", "--unit=" + upgradeUnit, "-p", "RuntimeMaxSec=30min"}, upgradeCmd(controller)...)
		if out, err := exec.CommandContext(ctx, "systemd-run", args...).CombinedOutput(); err != nil {
			return fmt.Errorf("installer gagal (%w), lihat journalctl -u %s di host. %s", err, upgradeUnit, strings.TrimSpace(string(out)))
		}
		return nil
	}
}

// upgrade: sudo sky-agent upgrade [--yes].
func upgrade(args []string) error {
	fs := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "jangan minta konfirmasi walau ada VM berjalan")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if os.Geteuid() != 0 {
		return errors.New("perlu root: sudo sky-agent upgrade")
	}
	st, c, err := fetchStats()
	if err != nil {
		return err
	}
	n := 0
	for _, v := range st.Active {
		if v.Status != "sleeping" {
			n++
		}
	}
	if n > 0 && !*yes {
		fmt.Printf("%d VM masih berjalan dan dihentikan bila ada versi baru. Sandbox hanya ditidurkan, isinya tetap ada. Untuk menunggu sampai selesai, pakai tombol Upgrade agent di konsol. Lanjutkan? [y/N] ", n)
		ans, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(ans)); a != "y" && a != "ya" {
			return errors.New("dibatalkan")
		}
	}
	a := upgradeCmd(c.ControllerURL)
	cmd := exec.Command(a[0], a[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}
