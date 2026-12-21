package main

import "testing"

func TestBaseImage(t *testing.T) {
	tmpl := "https://github.com/o/r/releases/download/{version}"
	for _, tc := range []struct{ explicit, ctrl, want string }{
		{"", "v0.2.0", "v0.2.0"},       // ikut versi rilis controller
		{"v0.1.9", "v0.2.0", "v0.1.9"}, // pin eksplisit menang
		{"", "dev", ""},                // build dev: tidak diatur
		{"", "v0.2.0-dev", ""},
		{"", "0.2.0", "v0.2.0"}, // dibangun lokal dengan SKY_VERSION tanpa "v"
	} {
		b := baseImage(tc.explicit, tmpl, tc.ctrl)
		if b.Version != tc.want {
			t.Errorf("%+v: version %q", tc, b.Version)
		}
		if tc.want != "" && b.URL != "https://github.com/o/r/releases/download/"+tc.want {
			t.Errorf("%+v: url %q", tc, b.URL)
		}
	}
}
