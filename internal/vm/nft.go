package vm

import (
	"bytes"
	"fmt"
	"net/netip"
	"strings"
	"text/template"
)

// Daftar tujuan yang selalu diblok dari VM (security-model §6).
var defaultDeny = []string{
	"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
	"169.254.0.0/16", // termasuk metadata cloud 169.254.169.254
	"172.16.0.0/12", "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15",
	"224.0.0.0/4", "240.0.0.0/4",
}

// FirewallConfig adalah input template tabel nftables milik agent.
type FirewallConfig struct {
	Uplink string       // interface ke internet
	Subnet netip.Prefix // subnet semua VM
	Deny   []string     // CIDR tambahan yang diblok
	Allow  []string     // CIDR pengecualian (diizinkan walau masuk daftar deny)
}

// Satu tabel milik agent: dibuat ulang utuh saat agent start, tidak menyentuh
// aturan lain di host. Chain berprioritas "filter - 1" sehingga drop di sini
// final, sebelum chain iptables-nft Docker (prioritas 0).
const nftTemplate = `table inet sky_runner
delete table inet sky_runner
table inet sky_runner {
	# Pasangan (veth host, IP guest) yang sah: mencegah guest memalsukan alamat sumber.
	set vm_addrs {
		type ifname . ipv4_addr
	}
	# Sandbox: terminal untuk setiap pemilik akun, jadi jalur spam email ditutup.
	set sandboxes {
		type ifname
	}
	set deny4 {
		type ipv4_addr
		flags interval
		auto-merge
		elements = { {{join .DenyAll ", "}} }
	}
{{- if .Allow}}
	set allow4 {
		type ipv4_addr
		flags interval
		auto-merge
		elements = { {{join .Allow ", "}} }
	}
{{- end}}

	chain input {
		type filter hook input priority filter - 1; policy accept;
		# VM tidak boleh menyentuh layanan apa pun di host (termasuk Docker, Postgres, SSH).
		iifname "srh*" drop
	}

	chain forward {
		type filter hook forward priority filter - 1; policy accept;
		iifname "srh*" iifname . ip saddr != @vm_addrs drop
		iifname "srh*" meta nfproto ipv6 drop
		iifname @sandboxes tcp dport 25 drop
{{- if .Allow}}
		iifname "srh*" oifname "{{.Uplink}}" ip daddr @allow4 accept
{{- end}}
		iifname "srh*" ip daddr @deny4 drop
		# Hanya keluar ke uplink: tidak ke VM lain, bridge Docker, atau interface lain.
		iifname "srh*" oifname != "{{.Uplink}}" drop
		iifname "srh*" accept
		oifname "srh*" ct state established,related accept
		oifname "srh*" drop
	}

	chain postrouting {
		type nat hook postrouting priority srcnat; policy accept;
		ip saddr {{.Subnet}} oifname "{{.Uplink}}" masquerade
	}
}
`

var tmpl = template.Must(template.New("nft").Funcs(template.FuncMap{"join": strings.Join}).Parse(nftTemplate))

// RenderFirewall menghasilkan ruleset untuk `nft -f -`.
func RenderFirewall(c FirewallConfig) (string, error) {
	if c.Uplink == "" || strings.ContainsAny(c.Uplink, "\" \t\n;{}") {
		return "", fmt.Errorf("nama uplink tidak valid: %q", c.Uplink)
	}
	if !c.Subnet.Addr().Is4() {
		return "", fmt.Errorf("subnet VM harus IPv4")
	}
	check := func(list []string) ([]string, error) {
		out := make([]string, 0, len(list))
		for _, s := range list {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			p, err := netip.ParsePrefix(s)
			if err != nil {
				if a, aerr := netip.ParseAddr(s); aerr == nil {
					p = netip.PrefixFrom(a, a.BitLen())
				} else {
					return nil, fmt.Errorf("CIDR tidak valid %q", s)
				}
			}
			if !p.Addr().Is4() {
				return nil, fmt.Errorf("hanya IPv4 yang didukung: %q", s)
			}
			out = append(out, p.Masked().String())
		}
		return out, nil
	}
	deny, err := check(append(append([]string{}, defaultDeny...), c.Deny...))
	if err != nil {
		return "", err
	}
	// Subnet VM sendiri juga diblok sebagai tujuan: VM tidak bisa saling menjangkau.
	deny = append(deny, c.Subnet.Masked().String())
	allow, err := check(c.Allow)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = tmpl.Execute(&buf, map[string]any{"DenyAll": deny, "Allow": allow, "Uplink": c.Uplink, "Subnet": c.Subnet.Masked()})
	return buf.String(), err
}

// addVMRule dan delVMRule mendaftarkan pasangan (veth, IP guest) yang sah.
func addVMRule(s Slot, sandbox bool) string { return vmRule("add", s, sandbox) }
func delVMRule(s Slot, sandbox bool) string { return vmRule("delete", s, sandbox) }

func vmRule(op string, s Slot, sandbox bool) string {
	r := fmt.Sprintf("%s element inet sky_runner vm_addrs { \"%s\" . %s }\n", op, s.HostIface, s.GuestIP)
	if sandbox {
		r += fmt.Sprintf("%s element inet sky_runner sandboxes { \"%s\" }\n", op, s.HostIface)
	}
	return r
}
