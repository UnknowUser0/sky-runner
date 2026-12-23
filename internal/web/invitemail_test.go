package web

import (
	"reflect"
	"strings"
	"testing"
)

func TestInviteMail(t *testing.T) {
	const link = "https://x.test/dashboard#/invite/a&b"
	for lang, want := range map[string]string{"": "menjadi admin", "id": "menjadi admin", "en": "as an admin", "xx": "as an admin"} {
		subj, text, html := inviteMail(link, "admin", lang)
		if subj == "" || !strings.Contains(text, want) || !strings.Contains(text, link) || !strings.Contains(html, "a&amp;b") || strings.Contains(text+html, "{") {
			t.Errorf("%q: %q %q %q", lang, subj, text, html)
		}
	}
	for lang, x := range inviteTexts { // terjemahan baru tidak boleh melewatkan satu bagian pun
		v := reflect.ValueOf(x)
		for i := range v.NumField() {
			if v.Field(i).String() == "" {
				t.Errorf("%s: %s kosong", lang, v.Type().Field(i).Name)
			}
		}
	}
}
