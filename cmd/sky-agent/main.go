// Command sky-agent adalah host agent: menjalankan microVM Firecracker untuk job
// yang di-claim dari controller. Berjalan sebagai root lewat systemd (ADR-0003).
package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/UnknowUser0/sky-runner/internal/agent"
	"github.com/UnknowUser0/sky-runner/internal/hoststats"
	"github.com/UnknowUser0/sky-runner/internal/relay"
	"github.com/UnknowUser0/sky-runner/internal/vm"
)

// Versi agent sendiri, terpisah dari control plane. Naikkan setiap kali isi agent berubah.
//
//go:embed VERSION
var versionRaw string

var version = strings.TrimSpace(versionRaw)

//go:embed completion.bash
var completion string

const usage = `sky-agent: host agent sky-runner

Pemakaian:
  sky-agent register --controller https://runner.contoh.com --join srj_... [--name host-1]
  sky-agent unregister [--purge] [--yes] [--force]
                       lepas host ini dari controller dan matikan service
  sky-agent run        jalankan agent (dipakai unit systemd sky-agent.service)

Mengelola service (tanpa systemctl):
  sky-agent start | stop | restart     jalankan, hentikan, atau restart service
  sky-agent enable | disable           jalan otomatis saat boot (sekaligus menyalakan / mematikan)
  sky-agent status                     kondisi service dan hubungan ke controller
  sky-agent logs [-f] [-n 100] [--since 1h]
  sky-agent stats [--json]             kapasitas, VM aktif, dan riwayat host ini
  sky-agent disk list                  disk di host ini yang bisa dipakai VM
  sky-agent disk add /dev/sdX          format disk KOSONG dan siapkan untuk VM
  sky-agent upgrade [--yes]            pasang versi agent yang dibawa controller
  sky-agent completion                 cetak autocomplete bash
  sky-agent version

Konfigurasi lewat environment (lihat deploy/agent.env.example).
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "register":
		err = register(os.Args[2:])
	case "start", "stop", "restart", "enable", "disable":
		err = serviceCtl(os.Args[1])
	case "status":
		err = status()
	case "logs":
		err = logs(os.Args[2:])
	case "stats":
		err = stats(os.Args[2:])
	case "unregister":
		err = unregister(os.Args[2:])
	case "upgrade":
		err = upgrade(os.Args[2:])
	case "disk":
		err = disk(os.Args[2:])
	case "completion":
		fmt.Print(completion)
	case "run":
		err = runAgent()
	case "version":
		fmt.Println(version)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func envInt(k string, def int) int {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil {
		return v
	}
	return def
}

func list(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func stateDir() string { return env("SKY_STATE_DIR", "/var/lib/sky-runner") }

type credentials struct {
	ControllerURL string `json:"controller_url"`
	HostID        string `json:"host_id"`
	HostToken     string `json:"host_token"`
}

func credPath() string { return filepath.Join(stateDir(), "agent", "credentials.json") }

// capacity menghitung sumber daya yang boleh dipakai VM: total host dikurangi cadangan.
// DiskGiB hanya disk utama; disk lain dilaporkan terpisah.
func capacity(disks []hoststats.Disk) (agent.Capacity, error) {
	memMiB, err := memTotalMiB()
	if err != nil {
		return agent.Capacity{}, err
	}
	c := agent.Capacity{
		VCPU:      runtime.NumCPU() - envInt("SKY_RESERVED_VCPU", 1),
		MemoryMiB: nominalMiB(memMiB) - envInt("SKY_RESERVED_MEMORY_MIB", 1024),
		DiskGiB:   1, // disk utama boleh penuh asal ada disk lain yang cukup
	}
	best := 0
	for _, d := range disks {
		if d.Path == "" {
			c.DiskGiB = max(1, d.VMGiB)
		}
		if d.Path == "" || d.Problem == "" {
			best = max(best, d.VMGiB)
		}
	}
	if c.VCPU < 1 || c.MemoryMiB < 1024 || best < 5 {
		return c, fmt.Errorf("kapasitas host terlalu kecil setelah cadangan: %+v", c)
	}
	return c, nil
}

// nominalMiB membulatkan RAM ke GiB terdekat. Kernel mengambil sebagian RAM, jadi mesin 12 GiB
// melapor sekitar 11,7 GiB; tanpa ini dua VM 5 GiB tidak muat walau cadangan host hanya 2 GiB.
func nominalMiB(mib int) int { return (mib + 512) / 1024 * 1024 }

// scratchBytes adalah ruang yang sudah ditulis VM yang berjalan. Penjadwal mengurangi jatah
// penuh tiap VM, jadi ruang ini harus dikembalikan ke total supaya tidak dihitung dua kali.
func scratchBytes(state string) (n uint64) {
	files, _ := filepath.Glob(filepath.Join(state, "jailer", "*", "*", "root", "scratch.ext4"))
	for _, f := range files {
		var st syscall.Stat_t
		if syscall.Lstat(f, &st) == nil {
			n += uint64(st.Blocks) * 512
		}
	}
	return n
}

func memTotalMiB() (int, error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if fs := strings.Fields(sc.Text()); len(fs) >= 2 && fs[0] == "MemTotal:" {
			kb, err := strconv.Atoi(fs[1])
			return kb / 1024, err
		}
	}
	return 0, errors.New("MemTotal tidak ditemukan")
}

// defaultUplink membaca interface default route dari /proc/net/route.
func defaultUplink() (string, error) {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return "", err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fs := strings.Fields(sc.Text())
		if len(fs) > 2 && fs[1] == "00000000" && fs[7] == "00000000" {
			return fs[0], nil
		}
	}
	return "", errors.New("default route tidak ditemukan; isi SKY_UPLINK")
}

func register(args []string) error {
	fs := flag.NewFlagSet("register", flag.ContinueOnError)
	ctrl := fs.String("controller", "", "URL controller, misal https://runner.contoh.com")
	join := fs.String("join", "", "join token dari `sky-runner host join-token`")
	hostname, _ := os.Hostname()
	name := fs.String("name", hostname, "nama host (unik)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *ctrl == "" || !strings.HasPrefix(*join, "srj_") {
		return errors.New("--controller dan --join (srj_...) wajib diisi")
	}
	if !strings.HasPrefix(*ctrl, "https://") && os.Getenv("SKY_ALLOW_HTTP") != "1" {
		return errors.New("controller harus https:// (token host dikirim lewat koneksi ini)")
	}
	disks := hostDisks()
	total, err := capacity(disks)
	if err != nil {
		return err
	}
	id, tok, err := agent.NewHTTPClient(*ctrl, "").Register(context.Background(), *join, *name, total, version, sysInfo(disks))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(credPath()), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(credentials{ControllerURL: strings.TrimRight(*ctrl, "/"), HostID: id, HostToken: tok}, "", "  ")
	if err := os.WriteFile(credPath(), b, 0o600); err != nil {
		return err
	}
	fmt.Printf("host terdaftar: %s (%s), kapasitas VM %d vCPU / %d MiB / %d GiB\n", id, *name, total.VCPU, total.MemoryMiB, total.DiskGiB)
	return nil
}

func runAgent() error {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	raw, err := os.ReadFile(credPath())
	if err != nil {
		return fmt.Errorf("host belum terdaftar (%w); jalankan `sky-agent register`", err)
	}
	var cred credentials
	if err := json.Unmarshal(raw, &cred); err != nil {
		return err
	}
	total, err := capacity(hostDisks())
	if err != nil {
		return err
	}
	subnet, err := netip.ParsePrefix(env("SKY_VM_SUBNET", "172.31.0.0/16"))
	if err != nil {
		return err
	}
	uplink := os.Getenv("SKY_UPLINK")
	if uplink == "" {
		if uplink, err = defaultUplink(); err != nil {
			return err
		}
	}
	cgParent, err := vm.PrepareCgroup()
	if err != nil {
		return err
	}
	rt, err := vm.New(vm.Config{
		StateDir:       stateDir(),
		Mounts:         mounts,
		FirecrackerBin: env("SKY_FIRECRACKER_BIN", "/usr/local/bin/firecracker"),
		JailerBin:      env("SKY_JAILER_BIN", "/usr/local/bin/jailer"),
		UIDBase:        envInt("SKY_UID_BASE", 60000),
		MaxVMs:         envInt("SKY_MAX_VMS", 64),
		Subnet:         subnet,
		Uplink:         uplink,
		DNS:            list(env("SKY_DNS", "1.1.1.1,8.8.8.8")),
		Deny:           list(os.Getenv("SKY_EGRESS_DENY")),
		Allow:          list(os.Getenv("SKY_EGRESS_ALLOW")),
		CgroupParent:   cgParent,
	})
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Info("agent berjalan", "host", cred.HostID, "controller", cred.ControllerURL, "uplink", uplink,
		"vcpu", total.VCPU, "memory_mib", total.MemoryMiB, "disk_gib", total.DiskGiB, "cgroup", cgParent)
	ctrl := agent.NewHTTPClient(cred.ControllerURL, cred.HostToken)
	// Image diunduh agent sendiri dari rilis, hanya yang dipilih admin di konsol.
	// Controller baru mengirim job untuk image yang sudah dilaporkan terpasang.
	keep := &agent.ImageKeeper{Ctrl: ctrl, HTTP: &http.Client{Timeout: 2 * time.Hour},
		Dir: filepath.Join(stateDir(), "images"), Arch: runtime.GOARCH, Log: log,
		OnDisks: func(ctx context.Context, selected []string) {
			dirs, want := prepareDisks(selected)
			mirror.Sync(ctx, dirs, want)
		}}
	mirror.Log = log
	go keep.Run(ctx, 15*time.Second)
	go relay.Serve(ctx, ctrl.Dial, rt.Dial, log)
	m := &agent.Manager{
		Ctrl:    ctrl,
		RT:      rt,
		Log:     log,
		Total:   total,
		Version: version,
		Probe:   probe,
		Upgrade: selfUpgrade(cred.ControllerURL),
		MaxVMs:  envInt("SKY_MAX_VMS", 64),
	}
	return m.Run(ctx)
}
