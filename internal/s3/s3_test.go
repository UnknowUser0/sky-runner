package s3

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// Contoh resmi AWS: "Authenticating Requests: Using Query Parameters (AWS Signature Version 4)".
func TestPresignAWSExample(t *testing.T) {
	u, _ := url.Parse("https://examplebucket.s3.amazonaws.com/test.txt")
	got := presign(u, "GET", "us-east-1", "AKIAIOSFODNN7EXAMPLE", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC), 24*time.Hour)
	if want := "aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"; !strings.HasSuffix(got, "&X-Amz-Signature="+want) {
		t.Fatal(got)
	}
}

func TestNew(t *testing.T) {
	for _, bad := range [][2]string{{"", "b"}, {"r2.example.com", "b"}, {"https://h/bucket", "b"}, {"https://h", ""}, {"https://h", "a/b"}} {
		if _, err := New(bad[0], bad[1], "auto", "k", "s"); err == nil {
			t.Errorf("%v diterima", bad)
		}
	}
}

// Alamat dari New harus ditandatangani dengan path yang benar-benar dikirim, yaitu diawali garis miring.
func TestPresignSignsSentPath(t *testing.T) {
	for _, endpoint := range []string{"https://acc.r2.cloudflarestorage.com", "https://acc.r2.cloudflarestorage.com/"} {
		b, err := New(endpoint, "kotak", "auto", "k", "s")
		if err != nil {
			t.Fatal(err)
		}
		for want, u := range map[string]*url.URL{"/kotak": b.base, "/kotak/sb/1.zst": b.base.JoinPath("sb/1.zst")} {
			sent, err := url.Parse(presign(u, "GET", "auto", "k", "s", time.Now(), time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			if u.EscapedPath() != want || sent.EscapedPath() != want {
				t.Errorf("ditandatangani %q, dikirim %q, seharusnya %q", u.EscapedPath(), sent.EscapedPath(), want)
			}
		}
	}
}
