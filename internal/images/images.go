// Package images adalah katalog image VM: apa saja yang ada, host mana yang bisa
// menjalankannya, dan file rilis mana yang diunduh. Dipakai controller dan agent.
package images

import "time"

const (
	LinuxX64   = "linux-x64"
	LinuxARM64 = "linux-arm64"
	// Default: image label dan host dari sebelum image bisa dipilih.
	Default = LinuxX64
)

// All: urutan tampil di konsol. Menambah image = satu baris di sini, di Files, dan
// di IMAGES pada ui/src/lib/format.js.
var All = []string{LinuxX64, LinuxARM64}

// Arch adalah arsitektur guest (GOARCH), "" bila image tidak dikenal.
func Arch(id string) string {
	switch id {
	case LinuxX64:
		return "amd64"
	case LinuxARM64:
		return "arm64"
	}
	return ""
}

// Label adalah label arsitektur GitHub untuk image ini (x64, arm64).
func Label(id string) string {
	if Arch(id) == "amd64" {
		return "x64"
	}
	return Arch(id)
}

// File: nama di rilis dan nama terpasang. *.gz diekstrak saat diunduh.
type File struct{ Remote, Local string }

// Files mengembalikan file yang dibutuhkan host berarsitektur hostArch untuk image id,
// nil bila host itu tidak bisa menjalankannya. guest.ext4 hanya ada pada image yang
// diemulasi: rootfs.ext4 berisi emulator, guest.ext4 rootfs yang dijalankannya.
func Files(hostArch, id string) []File {
	switch hostArch + "/" + id {
	case "amd64/" + LinuxX64:
		return []File{{"vmlinux", "vmlinux"}, {"rootfs.ext4.gz", "rootfs.ext4"}, {"software-list.txt", "software-list.txt"}}
	case "arm64/" + LinuxARM64:
		return []File{{"vmlinux-arm64", "vmlinux"}, {"rootfs-arm64.ext4.gz", "rootfs.ext4"}, {"software-list-arm64.txt", "software-list.txt"}}
	case "amd64/" + LinuxARM64:
		return []File{{"vmlinux", "vmlinux"}, {"emulator-arm64.ext4.gz", "rootfs.ext4"}, {"rootfs-arm64.ext4.gz", "guest.ext4"}, {"software-list-arm64.txt", "software-list.txt"}}
	}
	return nil
}

// Emulated: host bisa menjalankan image ini, tetapi CPU-nya diterjemahkan (jauh lebih lambat).
func Emulated(hostArch, id string) bool {
	return Files(hostArch, id) != nil && Arch(id) != hostArch
}

// Status adalah keadaan satu image di sebuah host, dilaporkan agent.
type Status struct {
	ID          string     `json:"id"`
	Version     string     `json:"version"` // terpasang; "" = belum ada
	Downloading bool       `json:"downloading,omitempty"`
	Error       string     `json:"error,omitempty"`     // unduhan terakhir gagal
	RemoveAt    *time.Time `json:"remove_at,omitempty"` // tidak dipilih lagi: dihapus pada waktu ini
}
