package web

import (
	"net/mail"
	"strings"
	"unicode"
)

// PasswordProblem mengembalikan alasan password ditolak, atau "" bila lolos:
// minimal 8 karakter dengan huruf kecil, huruf kapital, angka, dan simbol.
func PasswordProblem(p string) string {
	if len(p) > 256 {
		return "password maksimal 256 karakter"
	}
	var lower, upper, digit, symbol bool
	for _, r := range p {
		switch {
		case unicode.IsLower(r):
			lower = true
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsDigit(r):
			digit = true
		case !unicode.IsSpace(r):
			symbol = true
		}
	}
	if len([]rune(p)) < 8 || !lower || !upper || !digit || !symbol {
		return "password minimal 8 karakter dan memuat huruf kecil, huruf kapital, angka, dan simbol"
	}
	return ""
}

// normEmail memeriksa dan menormalkan alamat email (huruf kecil). ok=false bila bukan alamat polos.
func normEmail(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 || !strings.Contains(s[strings.LastIndex(s, "@"):], ".") {
		return "", false
	}
	return s, true
}
