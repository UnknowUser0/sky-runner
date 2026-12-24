package vm

import (
	"path"
	"strconv"
	"strings"
)

// Mount adalah satu filesystem yang bisa menampung VM.
type Mount struct {
	Path    string // "" = yang memuat StateDir; selain itu titik mount-nya
	Point   string
	Device  string
	FS      string
	Problem string // alasan tidak bisa dipakai VM; "" = bisa
}

// StateDirOn adalah direktori kerja VM di sebuah disk: StateDir di disk utama,
// <titik mount>/sky-runner-vms di disk lain. Isinya jailer/; image hanya ada di StateDir. Namanya khusus karena
// agent menghapus isinya.
func StateDirOn(stateDir, disk string) string {
	if disk == "" {
		return stateDir
	}
	return path.Join(disk, "sky-runner-vms")
}

// maxMountPath: socket di <titik mount>/sky-runner-vms/jailer/firecracker/<id>/root/v.sock_7000 tidak
// boleh melewati batas 107 byte alamat Unix socket.
const maxMountPath = 36

// ParseMounts membaca /proc/self/mountinfo. Hasil pertama selalu disk yang memuat stateDir.
// shortcut: hanya ext4, xfs, dan btrfs di atas /dev; tambah ZFS bila ada yang memintanya
func ParseMounts(mountinfo, stateDir string) []Mount {
	type entry struct{ dev, root, point, opts, fs, src string }
	var all []entry
	for _, line := range strings.Split(mountinfo, "\n") {
		pre, post, ok := strings.Cut(line, " - ")
		a, b := strings.Fields(pre), strings.Fields(post)
		if !ok || len(a) < 6 || len(b) < 2 {
			continue
		}
		e := entry{a[2], a[3], unescapeMount(a[4]), a[5], b[0], unescapeMount(b[1])}
		// Mount belakangan di titik yang sama menutupi yang lama (mis. ProtectHome milik systemd).
		for i := range all {
			if all[i].point == e.point {
				all = append(all[:i], all[i+1:]...)
				break
			}
		}
		all = append(all, e)
	}
	main := entry{}
	for _, e := range all {
		if (stateDir == e.point || strings.HasPrefix(stateDir, strings.TrimSuffix(e.point, "/")+"/")) && len(e.point) >= len(main.point) {
			main = e
		}
	}
	out := []Mount{{Point: main.point, Device: main.src, FS: main.fs}}
	seen := map[string]int{main.dev: 0}
	for _, e := range all {
		if e.dev == main.dev && len(e.point) < len(out[0].Point) && e.root == "/" {
			out[0].Point = e.point // bind mount systemd atas StateDir: tampilkan titik mount aslinya
		}
		usable := (e.fs == "ext4" || e.fs == "xfs" || e.fs == "btrfs") && strings.HasPrefix(e.src, "/dev/") &&
			(e.root == "/" || e.fs == "btrfs") && !hasOpt(e.opts, "ro")
		if !usable {
			continue
		}
		i, dup := seen[e.dev]
		if dup && (i == 0 || len(out[i].Point) <= len(e.point)) {
			continue // filesystem yang sama di titik mount lain
		}
		m := Mount{Path: e.point, Point: e.point, Device: e.src, FS: e.fs}
		switch {
		case hasOpt(e.opts, "nodev"):
			m.Problem = "Di-mount dengan opsi nodev."
		case hasOpt(e.opts, "noexec"):
			m.Problem = "Di-mount dengan opsi noexec."
		case len(e.point) > maxMountPath:
			m.Problem = "Titik mount terlalu panjang, paling banyak " + strconv.Itoa(maxMountPath) + " karakter."
		}
		if dup {
			out[i] = m
			continue
		}
		seen[e.dev] = len(out)
		out = append(out, m)
	}
	return out
}

func hasOpt(opts, want string) bool { return strings.Contains(","+opts+",", ","+want+",") }

// unescapeMount: kernel menulis spasi, tab, baris baru, dan backslash sebagai oktal.
func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}
