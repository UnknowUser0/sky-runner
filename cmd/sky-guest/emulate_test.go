//go:build linux

package main

import (
	"strings"
	"testing"
)

func TestQemuArgs(t *testing.T) {
	got := strings.Join(qemuArgs("console=ttyS0 init=/sbin/sky-guest ip=172.31.0.2::172.31.0.1:255.255.255.252::eth0:off:9.9.9.9: sky.allow_fork=1", 4096, 2), " ")
	for _, want := range []string{"-smp 2 -m 3584", "sky.emulated=1 sky.allow_fork=1", ":off:9.9.9.9: ", "file=/dev/vdc,readonly=on", "file=/dev/vdb,readonly=off"} {
		if !strings.Contains(got, want) {
			t.Errorf("tidak ada %q di: %s", want, got)
		}
	}
}
