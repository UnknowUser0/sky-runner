package vm

import (
	"reflect"
	"testing"
)

func TestParseMounts(t *testing.T) {
	const info = `24 1 8:2 / / rw,relatime shared:1 - ext4 /dev/sda2 rw
25 24 0:5 / /dev rw - devtmpfs udev rw
26 24 8:1 / /boot rw,relatime - ext4 /dev/sda1 rw
27 24 8:1 / /boot ro,relatime - ext4 /dev/sda1 rw
28 24 8:17 / /mnt/data rw,relatime shared:2 - ext4 /dev/sdb1 rw
29 24 8:17 / /srv rw,relatime shared:2 - ext4 /dev/sdb1 rw
30 24 8:17 /isi /mnt/a rw,relatime - ext4 /dev/sdb1 rw
31 24 8:33 / /home rw,relatime - xfs /dev/sdc1 rw
32 31 0:40 / /home ro - tmpfs tmpfs rw
33 24 8:49 / /media/usb\040satu rw,nosuid,nodev - ext4 /dev/sdd1 rw
34 24 8:65 / /mnt/nama-yang-sangat-panjang-sekali-lagi rw - xfs /dev/sde1 rw
35 24 0:50 / /mnt/c rw - 9p C:\134 rw
36 24 8:2 /var/lib/sky-runner /var/lib/sky-runner rw,relatime - ext4 /dev/sda2 rw
baris rusak`
	want := []Mount{
		{Point: "/", Device: "/dev/sda2", FS: "ext4"},
		{Path: "/srv", Point: "/srv", Device: "/dev/sdb1", FS: "ext4"},
		{Path: "/media/usb satu", Point: "/media/usb satu", Device: "/dev/sdd1", FS: "ext4", Problem: "Di-mount dengan opsi nodev."},
		{Path: "/mnt/nama-yang-sangat-panjang-sekali-lagi", Point: "/mnt/nama-yang-sangat-panjang-sekali-lagi", Device: "/dev/sde1", FS: "xfs", Problem: "Titik mount terlalu panjang, paling banyak 36 karakter."},
	}
	if got := ParseMounts(info, "/var/lib/sky-runner"); !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v", got)
	}
	// Disk kedua di-mount tepat di StateDir: disk sistem menjadi disk tambahan.
	got := ParseMounts("1 0 8:2 / / rw - ext4 /dev/sda2 rw\n2 1 8:17 / /var/lib/sky-runner rw - ext4 /dev/sdb1 rw", "/var/lib/sky-runner")
	if len(got) != 2 || got[0].Device != "/dev/sdb1" || got[1].Path != "/" || StateDirOn("/x", got[1].Path) != "/sky-runner-vms" {
		t.Fatalf("%+v", got)
	}
	if n := len(StateDirOn("", "/12345678901234567890123456789012345") + "/jailer/firecracker/sr-abcdefgh23456777/root/v.sock_7000"); n > 107 {
		t.Fatalf("alamat socket %d byte", n)
	}
}
