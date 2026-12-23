package main

import "testing"

func TestBaseImage(t *testing.T) {
	tmpl := "https://github.com/o/r/releases/download/{version}"
	for _, tc := range []struct{ explicit, ctrl, want string }{
		{"", "v0.9.0", "image-v0.5.0"}, // versi image sendiri, bukan versi controller
		{"v0.1.9", "v0.2.0", "v0.1.9"}, // pin eksplisit menang
		{"", "dev", ""},                // build dev: tidak diatur
		{"", "v0.2.0-dev", ""},
	} {
		b := baseImage(tc.explicit, tmpl, tc.ctrl, "image-v0.5.0")
		if b.Version != tc.want {
			t.Errorf("%+v: version %q", tc, b.Version)
		}
		if tc.want != "" && b.URL != "https://github.com/o/r/releases/download/"+tc.want {
			t.Errorf("%+v: url %q", tc, b.URL)
		}
	}
}
