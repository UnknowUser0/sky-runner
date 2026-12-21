package web

import (
	"os"
	"testing"
)

// Hash password memakai 600 ribu iterasi (benar untuk produksi) dan mendominasi
// waktu suite, terutama dengan -race di runner lambat. Test cukup 1000 iterasi.
func TestMain(m *testing.M) {
	pbkdf2Iter = 1000
	os.Exit(m.Run())
}
