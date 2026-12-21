package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/hoststats"
)

const unitName = "sky-agent"

// serviceCtl: start, stop, restart, enable, disable. Membungkus systemctl supaya
// operator tidak perlu mengingat nama unit.
func serviceCtl(action string) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("perlu root: sudo sky-agent %s", action)
	}
	args := []string{action}
	if action == "enable" || action == "disable" {
		args = append(args, "--now") // enable = nyalakan juga; disable = matikan juga
	}
	if out, err := exec.Command("systemctl", append(args, unitName)...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %v\n%s", action, err, strings.TrimSpace(string(out)))
	}
	past := map[string]string{"start": "dijalankan", "stop": "dihentikan", "restart": "di-restart", "enable": "diaktifkan (jalan otomatis saat boot) dan dijalankan", "disable": "dinonaktifkan dan dihentikan"}[action]
	fmt.Printf("service %s %s.\n", unitName, past)
	if action == "start" || action == "restart" || action == "enable" {
		time.Sleep(time.Second)
		fmt.Println("status:", systemdProp("ActiveState")+"/"+systemdProp("SubState"))
	}
	return nil
}

// systemdProp membaca satu properti unit; kosong bila systemd tidak ada.
func systemdProp(name string) string {
	out, err := exec.Command("systemctl", "show", unitName, "-p", name, "--value").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// logs meneruskan ke journalctl: sky-agent logs [-f] [-n 100] [--since 1h].
func logs(args []string) error {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	follow := fs.Bool("f", false, "ikuti log baru")
	n := fs.Int("n", 100, "jumlah baris terakhir")
	since := fs.String("since", "", "mulai dari waktu ini, mis. 1h atau \"2026-01-02 10:00\"")
	if err := fs.Parse(args); err != nil {
		return err
	}
	a := []string{"-u", unitName, "--no-pager", "-n", strconv.Itoa(*n)}
	if *since != "" {
		a = append(a, "--since", journalSince(*since))
	}
	if *follow {
		a = append(a, "-f")
	}
	cmd := exec.Command("journalctl", a...)
	cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return fmt.Errorf("journalctl keluar dengan kode %d (perlu root atau grup systemd-journal?)", ee.ExitCode())
		}
		return err
	}
	return nil
}

func loadCreds() (*credentials, error) {
	raw, err := os.ReadFile(credPath())
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, errors.New("tidak bisa membaca kredensial; jalankan dengan sudo")
		}
		return nil, fmt.Errorf("host belum terdaftar (%w)", err)
	}
	var c credentials
	return &c, json.Unmarshal(raw, &c)
}

func fetchStats() (*hoststats.HostStats, *credentials, error) {
	c, err := loadCreds()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	st, err := agent.NewHTTPClient(c.ControllerURL, c.HostToken).Stats(ctx)
	return st, c, err
}

// status: kondisi service lokal dan hubungan ke controller.
func status() error {
	fmt.Printf("sky-agent %s\n", version)
	state := systemdProp("ActiveState")
	if state == "" {
		fmt.Println("service:    tidak diketahui (systemd tidak tersedia?)")
	} else {
		fmt.Printf("service:    %s/%s", state, systemdProp("SubState"))
		if since := systemdProp("ActiveEnterTimestamp"); since != "" && state == "active" {
			fmt.Printf(", sejak %s", since)
		}
		fmt.Printf(", otomatis saat boot: %s\n", systemdProp("UnitFileState"))
		if pid := systemdProp("MainPID"); pid != "" && pid != "0" {
			fmt.Printf("pid:        %s\n", pid)
		}
	}
	st, c, err := fetchStats()
	if c != nil {
		fmt.Printf("controller: %s (host %s)\n", c.ControllerURL, c.HostID)
	}
	if err != nil {
		fmt.Printf("hubungan:   GAGAL: %v\n", err)
		return nil
	}
	beat := "belum ada"
	if st.LastBeat != nil {
		beat = since(*st.LastBeat) + " lalu"
	}
	fmt.Printf("hubungan:   OK, nama %q, status %s, heartbeat terakhir %s\n", st.Name, st.Status, beat)
	fmt.Printf("VM aktif:   %d (%d dari %d vCPU terpakai)\n", len(st.Active), st.Used.VCPU, st.Capacity.VCPU)
	return nil
}

func since(t time.Time) string {
	d := time.Since(t).Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%d dtk", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d mnt", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d jam", int(d.Hours()))
	}
	return fmt.Sprintf("%d hari", int(d.Hours()/24))
}

// stats: ringkasan total, 24 jam terakhir, dan VM yang aktif sekarang.
func stats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "keluaran JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, _, err := fetchStats()
	if err != nil {
		return err
	}
	if *asJSON {
		e := json.NewEncoder(os.Stdout)
		e.SetIndent("", "  ")
		return e.Encode(st)
	}
	fmt.Printf("host %s (%s), agent %s, terdaftar %s lalu\n", st.Name, st.Status, st.AgentVersion, since(st.RegisteredAt))
	fmt.Printf("kapasitas: %d vCPU, %d GiB RAM, %d GiB disk\n", st.Capacity.VCPU, st.Capacity.MemoryMiB/1024, st.Capacity.DiskGiB)
	fmt.Printf("terpakai:  %d vCPU (%d%%), %d GiB RAM, %d GiB disk\n\n", st.Used.VCPU, pct(st.Used.VCPU, st.Capacity.VCPU), st.Used.MemoryMiB/1024, st.Used.DiskGiB)

	fmt.Printf("VM aktif (%d)\n", len(st.Active))
	if len(st.Active) == 0 {
		fmt.Println("  tidak ada")
	}
	for _, v := range st.Active {
		job := "menunggu job"
		if v.Repo != "" {
			job = fmt.Sprintf("job #%d %s", v.JobID, v.Repo)
		}
		fmt.Printf("  %-14s %-10s %-18s %d vCPU  %s  (%s)\n", v.ID, v.Status, v.Label, v.VCPU, job, since(v.CreatedAt))
	}
	fmt.Println()
	row := func(name string, t hoststats.HostTotals) {
		fmt.Printf("  %-12s %6d VM %6d job %6d gagal %8.0f mnt VM  boot rata-rata %.1f dtk\n", name, t.VMs, t.Jobs, t.Failed, t.Minutes, t.AvgBoot)
	}
	fmt.Println("Riwayat")
	row("24 jam", st.Last24h)
	row("sejak daftar", st.Total)
	return nil
}

func pct(a, b int) int {
	if b == 0 {
		return 0
	}
	return a * 100 / b
}

// journalSince mengubah "10m"/"2h"/"1d" menjadi waktu relatif yang dimengerti journalctl ("-10min");
// nilai lain (mis. "2026-01-02 10:00") diteruskan apa adanya.
func journalSince(v string) string {
	if len(v) > 1 {
		if _, err := strconv.Atoi(v[:len(v)-1]); err == nil {
			switch v[len(v)-1] {
			case 's':
				return "-" + v[:len(v)-1] + "s"
			case 'm':
				return "-" + v[:len(v)-1] + "min"
			case 'h', 'd':
				return "-" + v
			}
		}
	}
	return v
}
