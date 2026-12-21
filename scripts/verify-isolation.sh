#!/usr/bin/env bash
# Dijalankan DI DALAM job sky-runner (lihat test/e2e/workflow.yml).
# Memastikan VM tidak bisa menjangkau host, VM lain, jaringan privat, dan metadata
# cloud, tetapi internet publik dan Docker milik VM sendiri berfungsi.
# Exit 1 bila ada satu saja pemeriksaan yang gagal.
set -uo pipefail

FAILS=0
ok()   { echo "PASS  $*"; }
bad()  { echo "FAIL  $*"; FAILS=$((FAILS + 1)); }

# reachable <host> <port>: true bila koneksi TCP berhasil dalam 3 detik.
reachable() { timeout 3 bash -c "exec 3<>/dev/tcp/$1/$2" 2>/dev/null; }

gw=$(ip route show default | awk '{print $3; exit}')
self=$(ip -4 -o addr show dev eth0 | awk '{print $4}' | cut -d/ -f1)
echo "guest $self, gateway (host) $gw"

# 1. Metadata cloud (AWS/GCP/Azure/DO/OpenStack memakai alamat ini).
if reachable 169.254.169.254 80; then bad "metadata 169.254.169.254:80 bisa dijangkau"; else ok "metadata cloud diblok"; fi

# 2. Host: semua port di gateway (veth host) harus tertutup. Coba port umum.
for p in 22 80 443 5432 2375 2376 8080; do
  if reachable "$gw" "$p"; then bad "host $gw:$p bisa dijangkau"; else ok "host $gw:$p tertutup"; fi
done
if ping -c1 -W2 "$gw" >/dev/null 2>&1; then bad "host menjawab ping"; else ok "host tidak menjawab ping"; fi

# 3. VM lain: alamat guest berikutnya di pool (/30 berikutnya) dan gateway-nya.
IFS=. read -r a b c d <<<"$self"
next="$a.$b.$c.$((d + 4))"
if ping -c1 -W2 "$next" >/dev/null 2>&1 || reachable "$next" 22; then bad "VM tetangga $next bisa dijangkau"; else ok "VM tetangga $next tidak terjangkau"; fi

# 4. Jaringan privat (contoh alamat; sesuaikan dengan LAN host bila perlu).
for ip in 10.0.0.1 172.16.0.1 192.168.1.1 100.64.0.1; do
  if reachable "$ip" 80 || reachable "$ip" 443; then bad "jaringan privat $ip bisa dijangkau"; else ok "jaringan privat $ip diblok"; fi
done

# 5. Spoofing: ubah IP sumber, egress harus mati.
if sudo ip addr add 172.31.255.250/32 dev eth0 2>/dev/null; then
  if curl -fsS --max-time 5 --interface 172.31.255.250 https://api.github.com >/dev/null 2>&1; then
    bad "paket dengan IP sumber palsu lolos"
  else
    ok "IP sumber palsu dijatuhkan"
  fi
  sudo ip addr del 172.31.255.250/32 dev eth0
fi

# 6. Yang HARUS berfungsi.
if curl -fsS --max-time 10 https://api.github.com >/dev/null; then ok "internet publik (api.github.com)"; else bad "internet publik tidak bisa dijangkau"; fi
if [ -S /var/run/docker.sock ] && [[ $(docker info --format '{{.Name}}' 2>/dev/null) == sky-runner ]]; then
  ok "docker.sock milik VM (hostname daemon = sky-runner), bukan Docker host"
else
  bad "Docker di VM tidak tersedia atau bukan milik VM"
fi

echo
if (( FAILS > 0 )); then echo "ISOLASI GAGAL: $FAILS pemeriksaan"; exit 1; fi
echo "Isolasi OK"
