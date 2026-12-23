package vm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

// fcAPI adalah client minimal REST API Firecracker lewat unix socket.
// Path di body (kernel, drive, vsock) relatif terhadap chroot jailer.
type fcAPI struct{ c *http.Client }

func newFCAPI(socketPath string) *fcAPI {
	return &fcAPI{c: &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		}},
	}}
}

func (a *fcAPI) put(ctx context.Context, path string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, "http://localhost"+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := a.c.Do(req)
	if err != nil {
		return fmt.Errorf("firecracker PUT %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("firecracker PUT %s: %d %s", path, resp.StatusCode, raw)
	}
	return nil
}

// guestDisk hanya ada pada image yang diemulasi (images.Files): rootfs yang dijalankan emulator.
const guestDisk = "guest.ext4"

// sandboxBytesPerSec: 100 Mbit/s per arah.
const sandboxBytesPerSec = 12_500_000

// bootConfig adalah semua yang dikirim ke Firecracker sebelum InstanceStart.
type bootConfig struct {
	BootArgs  string
	VCPU      int
	MemoryMiB int
	CID       uint32
	MAC       string
	Sandbox   bool // batasi laju jaringan
	GuestDisk bool // pasang guest.ext4 (read-only) sebagai /dev/vdc
}

// configureAndStart mengirim konfigurasi lalu InstanceStart.
// Endpoint dan field sesuai API Firecracker (docs/api_requests); perlu dicek ulang
// tiap upgrade versi Firecracker.
func (a *fcAPI) configureAndStart(ctx context.Context, c bootConfig) error {
	type step struct {
		path string
		body any
	}
	nic := map[string]any{"iface_id": "eth0", "guest_mac": c.MAC, "host_dev_name": "tap0"}
	if c.Sandbox {
		limit := map[string]any{"bandwidth": map[string]any{"size": sandboxBytesPerSec, "refill_time": 1000}}
		nic["rx_rate_limiter"], nic["tx_rate_limiter"] = limit, limit
	}
	steps := []step{
		{"/machine-config", map[string]any{"vcpu_count": c.VCPU, "mem_size_mib": c.MemoryMiB, "smt": false}},
		{"/boot-source", map[string]any{"kernel_image_path": "/vmlinux", "boot_args": c.BootArgs}},
		// Rootfs base read-only di level hypervisor: guest tidak bisa mengubah image bersama.
		{"/drives/rootfs", map[string]any{"drive_id": "rootfs", "path_on_host": "/rootfs.ext4", "is_root_device": true, "is_read_only": true}},
		{"/drives/scratch", map[string]any{"drive_id": "scratch", "path_on_host": "/scratch.ext4", "is_root_device": false, "is_read_only": false}},
		{"/network-interfaces/eth0", nic},
		{"/vsock", map[string]any{"guest_cid": c.CID, "uds_path": "/v.sock"}},
	}
	if c.GuestDisk {
		steps = append(steps, step{"/drives/guest", map[string]any{"drive_id": "guest", "path_on_host": "/" + guestDisk, "is_root_device": false, "is_read_only": true}})
	}
	steps = append(steps, step{"/actions", map[string]any{"action_type": "InstanceStart"}})
	for _, s := range steps {
		if err := a.put(ctx, s.path, s.body); err != nil {
			return err
		}
	}
	return nil
}
