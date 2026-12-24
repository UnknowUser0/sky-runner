package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// sshHost: nama host semu di setelan ssh pengguna, sehingga ssh, scp, dan editor bisa langsung
// memakai sbx_ID@sky-sbx.
const sshHost = "sky-sbx"

var sshNameRe = regexp.MustCompile(`^sbx_[a-z0-9]{1,40}$`)

func sshName(id string) string { return "sbx_" + strings.TrimPrefix(id, "sb-") }

// hostConfig adalah blok ssh untuk sky-sbx. Kunci host tiap sandbox disimpan di berkasnya sendiri (%r).
func (c *client) hostConfig(exe string) string {
	return strings.Join([]string{
		"# Dibuat oleh sky-sbx login; perubahan di sini akan ditimpa.",
		"Host " + sshHost,
		"  ProxyCommand " + quoteSSH(exe) + " proxy %r",
		"  IdentityFile " + quoteSSH(c.keyPath()),
		`  UserKnownHostsFile "` + strings.TrimSuffix(strings.TrimPrefix(quoteSSH(filepath.Join(c.dir, "known")), `"`), `"`) + `/%r"`,
		"  HostKeyAlias " + sshHost,
		"  StrictHostKeyChecking yes",
		"  UpdateHostKeys no",
		"  IdentitiesOnly yes",
		"  ServerAliveInterval 15",
	}, "\n") + "\n"
}

// setupSSH menulis blok itu ke berkas milik sky-sbx dan menambahkan satu baris Include ke ~/.ssh/config.
func (c *client) setupSSH() error {
	exe, err := exePath()
	if err != nil {
		return err
	}
	conf := filepath.Join(c.dir, "ssh_config")
	if err := os.WriteFile(conf, []byte(c.hostConfig(exe)), 0o600); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return includeSSH(filepath.Join(home, ".ssh", "config"), conf)
}

// includeSSH menaruh Include di baris pertama: sesudah blok Host, ia hanya berlaku untuk host itu.
func includeSSH(user, conf string) error {
	line := `Include "` + filepath.ToSlash(conf) + `"`
	have, err := os.ReadFile(user)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for l := range strings.Lines(string(have)) {
		if strings.TrimSpace(l) == line {
			return nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(user), 0o700); err != nil {
		return err
	}
	// Ditulis lewat berkas sementara supaya setelan pengguna tidak pernah terpotong. Berkas yang
	// berupa symlink (dotfiles) ditulis di tujuannya.
	if p, err := filepath.EvalSymlinks(user); err == nil {
		user = p
	}
	mode := os.FileMode(0o600)
	if st, err := os.Stat(user); err == nil {
		mode = st.Mode().Perm()
	}
	tmp := user + ".sky-sbx"
	if err := os.WriteFile(tmp, append([]byte(line+"\n\n"), have...), mode); err != nil {
		return err
	}
	return os.Rename(tmp, user)
}

// prepare dijalankan sebelum ssh membaca kunci host: memasang kunci perangkat dan mencatat kunci host.
func (c *client) prepare(ctx context.Context, name string) (id string, err error) {
	if !sshNameRe.MatchString(name) {
		return "", errors.New("nama harus sbx_ID; lihat: sky-sbx list")
	}
	id = "sb-" + strings.TrimPrefix(name, "sbx_")
	k, err := c.authorize(ctx, id)
	if err != nil {
		return "", err
	}
	if k.User != name {
		return "", errors.New("sandbox ini memakai base image lama. Pakai: sky-sbx ssh <nama>, atau buat sandbox baru setelah image host diperbarui")
	}
	known := filepath.Join(c.dir, "known")
	if err := os.MkdirAll(known, 0o700); err != nil {
		return "", err
	}
	return id, os.WriteFile(filepath.Join(known, name), []byte(sshHost+" "+k.HostKey+"\n"), 0o600)
}
