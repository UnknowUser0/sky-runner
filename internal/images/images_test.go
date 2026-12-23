package images

import "testing"

func TestFiles(t *testing.T) {
	for _, c := range []struct {
		arch, id     string
		ok, emulated bool
	}{
		{"amd64", LinuxX64, true, false},
		{"amd64", LinuxARM64, true, true},
		{"arm64", LinuxARM64, true, false},
		{"arm64", LinuxX64, false, false},
		{"riscv64", LinuxARM64, false, false},
		{"amd64", "windows", false, false},
	} {
		if ok := Files(c.arch, c.id) != nil; ok != c.ok || Emulated(c.arch, c.id) != c.emulated {
			t.Errorf("%s di %s: ok=%v emulated=%v", c.id, c.arch, ok, Emulated(c.arch, c.id))
		}
	}
	for _, id := range All {
		if Arch(id) == "" || Label(id) == "" {
			t.Errorf("%s belum lengkap di katalog", id)
		}
	}
}
