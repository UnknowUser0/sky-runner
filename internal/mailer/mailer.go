// Package mailer mengirim email lewat SMTP (STARTTLS di port 587, TLS langsung di 465).
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Config adalah pengaturan SMTP dari environment. Host atau From kosong = email mati.
type Config struct {
	Host     string
	Port     int
	User     string
	Password string
	From     string // "sky-runner <noreply@contoh.com>" atau alamat saja
}

func (c Config) Enabled() bool { return c.Host != "" && c.From != "" }

// Send mengirim satu email teks + HTML. Alamat dan subjek dicek supaya tidak bisa menyisipkan header.
func (c Config) Send(ctx context.Context, to, subject, text, html string) error {
	if !c.Enabled() {
		return errors.New("SMTP belum diatur (SKY_SMTP_HOST dan SKY_SMTP_FROM)")
	}
	rcpt, err := mail.ParseAddress(to)
	if err != nil || strings.ContainsAny(to, "\r\n") {
		return errors.New("alamat email tujuan tidak valid")
	}
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return errors.New("SKY_SMTP_FROM tidak valid")
	}
	port := c.Port
	if port == 0 {
		port = 587
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(port))
	d := &net.Dialer{Timeout: 15 * time.Second}
	var conn net.Conn
	if port == 465 {
		conn, err = (&tls.Dialer{NetDialer: d, Config: &tls.Config{ServerName: c.Host}}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("smtp: %w", err)
	}
	defer cl.Close()
	if port != 465 {
		if ok, _ := cl.Extension("STARTTLS"); ok {
			if err := cl.StartTLS(&tls.Config{ServerName: c.Host}); err != nil {
				return fmt.Errorf("smtp starttls: %w", err)
			}
		} else if c.User != "" {
			return errors.New("smtp: server tidak menawarkan STARTTLS; password tidak dikirim tanpa enkripsi")
		}
	}
	if c.User != "" {
		if err := cl.Auth(smtp.PlainAuth("", c.User, c.Password, c.Host)); err != nil {
			return fmt.Errorf("smtp auth: %w", err)
		}
	}
	if err := cl.Mail(from.Address); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if err := cl.Rcpt(rcpt.Address); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	w, err := cl.Data()
	if err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if _, err := w.Write(build(from, rcpt, subject, text, html)); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp: %w", err)
	}
	return cl.Quit()
}

func qp(s string) string {
	var b bytes.Buffer
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(s))
	_ = w.Close()
	return b.String()
}

func build(from, to *mail.Address, subject, text, html string) []byte {
	rb := make([]byte, 8)
	_, _ = rand.Read(rb)
	id := hex.EncodeToString(rb)
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(subject)
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("From", from.String())
	h("To", to.String())
	h("Subject", mime.QEncoding.Encode("utf-8", subject))
	h("Date", time.Now().Format(time.RFC1123Z))
	h("Message-ID", "<"+id+"@sky-runner>")
	h("MIME-Version", "1.0")
	h("Content-Type", `multipart/alternative; boundary="sky-`+id+`"`)
	b.WriteString("\r\n")
	for _, p := range []struct{ typ, body string }{{"text/plain", text}, {"text/html", html}} {
		fmt.Fprintf(&b, "--sky-%s\r\nContent-Type: %s; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n%s\r\n", id, p.typ, qp(p.body))
	}
	fmt.Fprintf(&b, "--sky-%s--\r\n", id)
	return b.Bytes()
}
