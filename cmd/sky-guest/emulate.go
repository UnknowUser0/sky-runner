//go:build linux

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Host x86 tidak bisa menjalankan guest ARM lewat KVM. Untuk itu microVM x86 biasa
// dipakai sebagai pembungkus: rootfs-nya hanya berisi sky-guest, QEMU, dan kernel
// ARM (emulatorKernel). QEMU menerjemahkan CPU ARM di dalam microVM, jadi batas
// isolasi job tetap KVM + jailer, bukan QEMU.
//
//	luar : /dev/vda rootfs emulator, /dev/vdb scratch, /dev/vdc rootfs ARM
//	dalam: /dev/vda rootfs ARM,      /dev/vdb scratch, /dev/vdc JIT config
const (
	emulatorKernel = "/opt/arm64/Image"
	emulatedFlag   = "sky.emulated=1" // boot arg untuk guest di dalam
	jitDisk        = "/dev/vdc"
	emuOverheadMiB = 512 // kernel luar + QEMU + cache terjemahan
)

func isEmulator() bool { _, err := os.Stat(emulatorKernel); return err == nil }

func emulate() {
	mount("proc", "/proc", "proc", 0, "")
	mount("devtmpfs", "/dev", "devtmpfs", 0, "")
	mount("tmpfs", "/run", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=755")
	r := newReaper()
	go r.loop()

	cfg, err := fetchJIT(60 * time.Second)
	if err != nil {
		fatal("ambil JIT config: %v", err)
	}
	// Ukuran disk raw harus kelipatan 512; guest membuang spasi di ujungnya.
	pad := strings.Repeat(" ", 512-len(cfg)%512)
	if err := os.WriteFile("/run/jit", []byte(cfg+pad), 0o600); err != nil {
		fatal("tulis JIT config: %v", err)
	}
	for _, p := range []string{"/run/jit", "/dev/vdb", jitDisk} {
		if err := os.Chown(p, runnerUID, runnerGID); err != nil {
			fatal("chown %s: %v", p, err)
		}
	}
	var si unix.Sysinfo_t
	if err := unix.Sysinfo(&si); err != nil {
		fatal("sysinfo: %v", err)
	}
	cmdline, _ := os.ReadFile("/proc/cmdline")
	cmd := exec.Command("/usr/bin/qemu-system-aarch64",
		qemuArgs(string(cmdline), int(uint64(si.Totalram)*uint64(si.Unit)>>20), unixCPUs())...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: runnerUID, Gid: runnerGID}}
	done, err := r.start(cmd)
	if err != nil {
		fatal("start qemu: %v", err)
	}
	logf("menjalankan guest ARM lewat emulasi (lebih lambat dari ARM asli)")
	status := <-done
	logf("guest ARM berhenti (exit %d), mematikan VM", status.ExitStatus())
	shutdown()
}

func unixCPUs() int {
	var set unix.CPUSet
	if unix.SchedGetaffinity(0, &set) != nil {
		return 1
	}
	return max(set.Count(), 1)
}

// qemuArgs: jaringan lewat user mode (NAT) QEMU, DNS dan sky.* diteruskan dari boot arg luar.
func qemuArgs(cmdline string, memMiB, cpus int) []string {
	args := "console=ttyAMA0 panic=1 init=/sbin/sky-guest " + emulatedFlag
	var dns [2]string
	for _, f := range strings.Fields(cmdline) {
		if v, ok := strings.CutPrefix(f, "ip="); ok {
			// ip=client:server:gw:netmask:hostname:device:autoconf:dns0:dns1
			if p := strings.Split(v, ":"); len(p) >= 9 {
				dns = [2]string{p[7], p[8]}
			}
		} else if strings.HasPrefix(f, "sky.") {
			args += " " + f
		}
	}
	args += fmt.Sprintf(" root=/dev/vda ro ip=10.0.2.15::10.0.2.2:255.255.255.0::eth0:off:%s:%s", dns[0], dns[1])
	disk := func(id, file, ro string) []string {
		return []string{"-drive", "if=none,id=" + id + ",format=raw,file=" + file + ",readonly=" + ro}
	}
	out := []string{
		"-M", "virt,gic-version=3", "-cpu", "neoverse-n1", "-accel", "tcg,thread=multi,tb-size=256",
		"-smp", fmt.Sprint(cpus), "-m", fmt.Sprint(max(memMiB-emuOverheadMiB, 512)),
		"-nodefaults", "-no-user-config", "-display", "none", "-serial", "stdio", "-no-reboot",
		"-kernel", emulatorKernel, "-append", args,
		"-netdev", "user,id=net,ipv6=off", "-device", "virtio-net-device,netdev=net",
	}
	out = append(out, disk("root", jitDisk, "on")...)
	out = append(out, disk("scratch", "/dev/vdb", "off")...)
	out = append(out, disk("jit", "/run/jit", "on")...)
	// Kernel memberi nama vda, vdb, vdc menurut alamat transport virtio-mmio.
	for i, id := range []string{"root", "scratch", "jit"} {
		out = append(out, "-device", fmt.Sprintf("virtio-blk-device,drive=%s,bus=virtio-mmio-bus.%d", id, i))
	}
	return out
}
