package web

import (
	"cmp"
	"html"
	"strings"
)

// inviteText adalah isi email undangan dalam satu bahasa. {link} dan {role} diisi saat dikirim.
type inviteText struct{ Admin, User, Subject, Title, Intro, Button, Note, Plain string }

// inviteTexts per kode bahasa konsol (ui/src/locales/index.js). Bahasa yang belum ada memakai Inggris.
var inviteTexts = map[string]inviteText{
	"id": {
		Admin: "admin", User: "pengguna",
		Subject: "Undangan masuk ke sky-runner",
		Title:   "Undangan ke sky-runner",
		Intro:   "Anda diundang menjadi {role}. Buat password untuk menyelesaikan akun Anda.",
		Button:  "Buat akun",
		Note:    "Tautan berlaku 7 hari. Abaikan email ini bila Anda tidak merasa diundang.",
		Plain:   "Anda diundang menjadi {role} di sky-runner.\n\nBuka tautan ini untuk membuat password dan akun Anda (berlaku 7 hari):\n{link}\n\nAbaikan email ini bila Anda tidak merasa diundang.",
	},
	"en": {
		Admin: "an admin", User: "a user",
		Subject: "Your invitation to sky-runner",
		Title:   "Invitation to sky-runner",
		Intro:   "You're invited to join as {role}. Create a password to finish your account.",
		Button:  "Create account",
		Note:    "The link is valid for 7 days. Ignore this email if you weren't expecting it.",
		Plain:   "You're invited to join sky-runner as {role}.\n\nOpen this link to create your password and account (valid for 7 days):\n{link}\n\nIgnore this email if you weren't expecting it.",
	},
}

// inviteMail menyusun email undangan. lang adalah bahasa konsol admin yang mengundang.
func inviteMail(link, role, lang string) (subject, text, htmlBody string) {
	t, ok := inviteTexts[cmp.Or(lang, "id")]
	if !ok {
		t = inviteTexts["en"]
	}
	as := t.User
	if role == "admin" {
		as = t.Admin
	}
	fill := strings.NewReplacer("{link}", link, "{role}", as).Replace
	esc := func(s string) string { return html.EscapeString(fill(s)) }
	return t.Subject, fill(t.Plain),
		`<div style="font-family:system-ui,sans-serif;max-width:480px;margin:0 auto;padding:24px;color:#1a1a1a">` +
			`<h2 style="margin:0 0 12px">` + esc(t.Title) + `</h2>` +
			`<p>` + esc(t.Intro) + `</p>` +
			`<p style="margin:24px 0"><a href="` + esc("{link}") + `" style="background:#17150f;color:#fff;padding:12px 22px;text-decoration:none;font-weight:600;display:inline-block">` + esc(t.Button) + `</a></p>` +
			`<p style="color:#666;font-size:13px">` + esc(t.Note) + `</p></div>`
}
