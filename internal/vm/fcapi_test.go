package vm

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

// Server tiruan API Firecracker di unix socket: memastikan urutan dan isi request.
func TestConfigureAndStart(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "api.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	bodies := map[string]map[string]any{}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			http.Error(w, "method", 405)
			return
		}
		var b map[string]any
		_ = json.NewDecoder(r.Body).Decode(&b)
		paths = append(paths, r.URL.Path)
		bodies[r.URL.Path] = b
		if r.URL.Path == "/vsock" && b["guest_cid"] == float64(0) {
			http.Error(w, `{"fault_message":"cid"}`, 400)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})}
	go srv.Serve(ln)
	defer srv.Close()

	err = newFCAPI(sock).configureAndStart(context.Background(), bootConfig{BootArgs: "console=ttyS0", VCPU: 2, MemoryMiB: 4096, CID: 3, MAC: "06:00:ac:1f:00:02"})
	if err != nil {
		t.Fatal(err)
	}
	if paths[len(paths)-1] != "/actions" || bodies["/actions"]["action_type"] != "InstanceStart" {
		t.Fatalf("InstanceStart harus terakhir: %v", paths)
	}
	if bodies["/drives/rootfs"]["is_read_only"] != true || bodies["/drives/scratch"]["is_read_only"] != false {
		t.Fatal("rootfs harus read-only, scratch read-write")
	}
	if bodies["/machine-config"]["vcpu_count"] != float64(2) || bodies["/network-interfaces/eth0"]["host_dev_name"] != "tap0" {
		t.Fatalf("config salah: %v", bodies)
	}
	if _, ok := bodies["/network-interfaces/eth0"]["tx_rate_limiter"]; ok {
		t.Fatal("jaringan job tidak dibatasi")
	}
	if err := newFCAPI(sock).configureAndStart(context.Background(), bootConfig{CID: 3, Sandbox: true}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"rx_rate_limiter", "tx_rate_limiter"} {
		l, _ := bodies["/network-interfaces/eth0"][k].(map[string]any)
		if b, _ := l["bandwidth"].(map[string]any); b["size"] != float64(12_500_000) || b["refill_time"] != float64(1000) {
			t.Fatalf("%s = %v", k, l)
		}
	}
	paths = nil
	if err := newFCAPI(sock).configureAndStart(context.Background(), bootConfig{CID: 0}); err == nil {
		t.Fatal("error dari Firecracker harus diteruskan")
	}
	if paths[len(paths)-1] == "/actions" {
		t.Fatal("tidak boleh InstanceStart setelah konfigurasi gagal")
	}
}
