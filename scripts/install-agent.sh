#!/usr/bin/env bash
# Memasang, memperbarui, atau me-rollback host agent sky-runner sebagai systemd service.
# Mesin ini (x86_64 atau aarch64) butuh KVM, tetapi TIDAK butuh Docker: sky-agent
# diunduh dari control plane (diverifikasi sha256). Image VM diunduh sky-agent sendiri
# setelah dipilih untuk host ini di konsol, hanya sekali per versi.
#
# Pemasangan baru: salin perintah dari konsol web (Host > Tambah host), bentuknya
#   curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash -s -- \
#     --controller https://runner.contoh.com --join srj_...
# Dari clone repo juga bisa:
#   sudo ./scripts/install-agent.sh --controller https://runner.contoh.com --join srj_...
# Upgrade agent (host sudah terdaftar; controller diambil dari pendaftaran):
#   curl -fsSL https://runner.contoh.com/install/agent.sh | sudo bash
# atau tombol Upgrade agent di konsol, atau: sudo sky-agent upgrade
# Kembali ke binary sebelumnya:
#   sudo bash install-agent.sh --rollback
#
# Opsi: --controller URL   alamat control plane (default: dari pendaftaran sebelumnya)
#       --join TOKEN       join token sekali pakai (hanya untuk host baru)
#       --name host-1      nama host (default: hostname, huruf kecil)
#       --allow-http       izinkan controller http:// (hanya untuk uji lokal)
set -euo pipefail

ARCH=$(uname -m)     # x86_64 atau aarch64; yang lain ditolak preflight
FC_VERSION=v1.18.0   # dipin; ganti bersama pengujian e2e (docs/operations.md)
BIN_DIR=/usr/local/bin
ETC_DIR=/etc/sky-runner
STATE_DIR=/var/lib/sky-runner
UNIT=/etc/systemd/system/sky-agent.service

usage() {
  cat <<'USAGE'
Pemasangan baru: salin perintah dari konsol web control plane (Host > Tambah host).
Upgrade:  curl -fsSL https://<control-plane>/install/agent.sh | sudo bash
Rollback: sudo bash install-agent.sh --rollback
Opsi: --controller URL, --join TOKEN, --name NAMA, --allow-http (uji lokal), --rollback
USAGE
}

# Seluruh isi ada di dalam main() dan baru dijalankan di baris terakhir. Dengan
# `curl ... | bash`, bash membaca skrip dari stdin; perintah di tengah jalan
# (apt-get, sky-agent) yang membaca stdin bisa menelan sisa skrip. Fungsi
# di-parse utuh dulu, jadi aman. Juga mencegah skrip setengah terunduh dijalankan.
main() {
# File pendamping (preflight.sh, unit systemd, contoh agent.env) diambil dari
# clone repo bila skrip dijalankan dari sana, selain itu diunduh dari control plane.
REPO=
src=${BASH_SOURCE[0]:-}
if [[ -n $src && -f $src ]]; then
  d=$(cd "$(dirname "$src")/.." && pwd)
  [[ -f $d/deploy/sky-agent.service && -f $d/scripts/preflight.sh ]] && REPO=$d
fi

JOIN=; CONTROLLER=; NAME=$(hostname); NAME=${NAME,,}; ROLLBACK=0; ALLOW_HTTP=${SKY_ALLOW_HTTP:-0}
while [[ $# -gt 0 ]]; do
  case "$1" in
    --join) JOIN=${2:-}; shift 2 ;;
    --controller) CONTROLLER=${2:-}; shift 2 ;;
    --name) NAME=${2:-}; shift 2 ;;
    --rollback) ROLLBACK=1; shift ;;
    --allow-http) ALLOW_HTTP=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "argumen tidak dikenal: $1" >&2; exit 2 ;;
  esac
done

if [[ $EUID -ne 0 ]]; then echo "Jalankan dengan sudo." >&2; exit 1; fi

CHANGED=0 # 1 bila ada yang diganti; agent hanya di-restart (VM berjalan ikut mati) bila perlu
install_bin() { # install_bin <sumber> <nama>: simpan versi lama sebagai <nama>.prev
  local src=$1 name=$2
  if cmp -s "$src" "$BIN_DIR/$name"; then return 0; fi # sama: .prev tetap versi sebelumnya
  CHANGED=1
  if [[ -f "$BIN_DIR/$name" ]]; then cp -p "$BIN_DIR/$name" "$BIN_DIR/$name.prev"; fi
  install -m 0755 -o root -g root "$src" "$BIN_DIR/$name.new"
  mv -f "$BIN_DIR/$name.new" "$BIN_DIR/$name"
}

# Swap 1/4 RAM supaya proses host tidak langsung dibunuh saat RAM habis. Swap yang sudah
# diatur (aktif atau di fstab) dibiarkan. Gagal di sini tidak membatalkan pemasangan.
# microVM tidak memakai swap ini (memory.swap.max=0): RAM tenant tidak ditulis ke disk.
ensure_swap() {
  local file=${SWAP_FILE:-/swapfile} fstab=${FSTAB:-/etc/fstab} mib free
  if [[ -n $(swapon --show --noheadings) ]] || awk '$1 !~ /^#/ && $3 == "swap" {f = 1} END {exit !f}' "$fstab"; then
    echo "  sudah diatur, tidak diubah"; return 0
  fi
  if [[ -e $file ]]; then echo "  $file sudah ada tetapi tidak aktif; dilewati" >&2; return 0; fi
  mib=$(awk '/^MemTotal:/ {print int(($2 + 4095) / 4096)}' /proc/meminfo) # KiB / 1024 / 4, dibulatkan ke atas
  free=$(df -Pm "$(dirname "$file")" | awk 'NR == 2 {print $4}')
  if (( free < mib + 20480 )); then
    echo "  dilewati: butuh ${mib} MiB dan sisa 20 GiB, disk bebas hanya ${free} MiB" >&2; return 0
  fi
  if ( umask 077; fallocate -l "${mib}M" "$file" ) && mkswap "$file" >/dev/null && swapon "$file"; then
    # Baris baru di depan: baris terakhir fstab belum tentu diakhiri newline.
    printf '\n%s none swap sw 0 0\n' "$file" >> "$fstab"
    echo "  $file ${mib} MiB aktif"
  else
    rm -f -- "$file"
    echo "  gagal membuat swap (filesystem mungkin tidak mendukung); pemasangan dilanjutkan tanpa swap" >&2
  fi
}

if [[ $ROLLBACK -eq 1 ]]; then
  for b in sky-agent firecracker jailer; do
    if [[ -f "$BIN_DIR/$b.prev" ]]; then
      mv -f "$BIN_DIR/$b.prev" "$BIN_DIR/$b"
      echo "rollback: $b"
    fi
  done
  systemctl restart sky-agent
  exit 0
fi

# --- dependensi sistem ---------------------------------------------------------
# Hanya paket distro; tidak ada Docker atau toolchain build di host agent.
# nftables.service sengaja tidak diaktifkan: /etc/nftables.conf bawaan Debian
# memuat "flush ruleset" yang akan menghapus aturan sky-runner dan Docker saat boot.
need=()
command -v nft >/dev/null || need+=(nftables)
command -v ip >/dev/null || need+=(iproute2)
command -v mkfs.ext4 >/dev/null || need+=(e2fsprogs)
command -v curl >/dev/null || need+=(curl)
[[ -f /etc/ssl/certs/ca-certificates.crt ]] || need+=(ca-certificates)
if (( ${#need[@]} > 0 )); then
  if ! command -v apt-get >/dev/null; then
    echo "Pasang dulu: ${need[*]} (pemasangan otomatis hanya untuk Debian/Ubuntu)." >&2; exit 1
  fi
  echo "== memasang paket: ${need[*]}"
  apt-get update -q
  DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends "${need[@]}"
fi
modprobe tun 2>/dev/null || true

WORK=$(mktemp -d /tmp/sky-agent-install.XXXXXX)
trap 'rm -rf -- "${WORK:?}"' EXIT   # :? menolak menghapus bila variabel kosong

# --- controller dan token untuk unduhan -------------------------------------------
CRED="$STATE_DIR/agent/credentials.json"
if [[ -f $CRED ]]; then
  [[ -n $CONTROLLER ]] || CONTROLLER=$(sed -n 's/.*"controller_url": *"\([^"]*\)".*/\1/p' "$CRED")
  TOKEN=$(sed -n 's/.*"host_token": *"\([^"]*\)".*/\1/p' "$CRED")
else
  if [[ -z $JOIN ]]; then
    echo "Host belum terdaftar. Salin perintah pemasangan dari konsol web control plane (Host > Tambah host)." >&2
    exit 1
  fi
  TOKEN=$JOIN
fi
if [[ -z $CONTROLLER ]]; then echo "isi --controller https://<alamat-control-plane>" >&2; exit 1; fi
CONTROLLER=${CONTROLLER%/}
case "$CONTROLLER" in
  https://*) ;;
  http://*)
    if [[ $ALLOW_HTTP != 1 ]]; then
      echo "--controller harus https:// (token dikirim lewat koneksi ini). Untuk uji lokal: --allow-http" >&2; exit 1
    fi
    echo "PERINGATAN: controller http://, token dikirim tanpa TLS (hanya untuk uji lokal)." >&2 ;;
  *) echo "--controller harus diawali https://" >&2; exit 1 ;;
esac
if [[ -z $TOKEN ]]; then echo "token host tidak terbaca dari $CRED" >&2; exit 1; fi
# Token lewat file header (curl -H @file), bukan argumen: argumen terlihat di ps.
( umask 077; printf 'Authorization: Bearer %s\n' "$TOKEN" > "$WORK/auth" )

# File pendamping dari control plane (versinya sama dengan controller).
if [[ -z $REPO ]]; then
  REPO=$WORK/repo
  mkdir -p "$REPO/scripts" "$REPO/deploy"
  for f in preflight.sh:scripts/preflight.sh sky-agent.service:deploy/sky-agent.service agent.env.example:deploy/agent.env.example; do
    curl -fsS --retry 3 "$CONTROLLER/install/${f%%:*}" -o "$REPO/${f#*:}"
  done
fi

echo "== preflight (agent)"
bash "$REPO/scripts/preflight.sh" --role agent

echo "== swap"
ensure_swap

echo "== Firecracker $FC_VERSION"
url="https://github.com/firecracker-microvm/firecracker/releases/download/$FC_VERSION/firecracker-$FC_VERSION-$ARCH.tgz"
curl -fsSL -o "$WORK/fc.tgz" "$url"
curl -fsSL -o "$WORK/fc.tgz.sha256.txt" "$url.sha256.txt"
expected=$(awk '{print $1}' "$WORK/fc.tgz.sha256.txt")
actual=$(sha256sum "$WORK/fc.tgz" | awk '{print $1}')
if [[ -z $expected || $expected != "$actual" ]]; then
  echo "checksum Firecracker tidak cocok (expected $expected, actual $actual)" >&2
  exit 1
fi
mkdir "$WORK/fc"
tar -xzf "$WORK/fc.tgz" -C "$WORK/fc"
# Layout tarball: release-<ver>-<arch>/{firecracker,jailer}-<ver>-<arch> (perlu dicek ulang tiap versi)
fc_bin=$(find "$WORK/fc" -type f -name "firecracker-$FC_VERSION-$ARCH" | head -1)
jl_bin=$(find "$WORK/fc" -type f -name "jailer-$FC_VERSION-$ARCH" | head -1)
if [[ -z $fc_bin || -z $jl_bin ]]; then echo "binary firecracker/jailer tidak ditemukan di tarball" >&2; exit 1; fi
install_bin "$fc_bin" firecracker
install_bin "$jl_bin" jailer

echo "== artefak dari $CONTROLLER"
curl -fsS --retry 3 -H @"$WORK/auth" "$CONTROLLER/agent/v1/artifacts" -o "$WORK/manifest.json"
manifest_sum() { # manifest_sum <nama>: sha256 dari manifest (urutan field tetap: name,size,sha256)
  grep -o "\"name\":\"$1\",\"size\":[0-9]*,\"sha256\":\"[0-9a-f]*\"" "$WORK/manifest.json" | sed 's/.*"sha256":"//; s/"$//'
}
# fetch <nama> <tujuan>: unduh bila sha256 berbeda; tulis <tujuan>.new lalu rename.
# Mengembalikan 0 bila file berubah, 1 bila sudah sama.
fetch() {
  local name=$1 dest=$2 want got
  want=$(manifest_sum "$name")
  if [[ -z $want ]]; then echo "artefak $name tidak ada di control plane" >&2; return 2; fi
  if [[ -f $dest ]] && [[ $(sha256sum "$dest" | awk '{print $1}') == "$want" ]]; then
    echo "  $name: sudah terbaru"; return 1
  fi
  echo "  $name: mengunduh"
  curl -fsS --retry 3 -H @"$WORK/auth" "$CONTROLLER/agent/v1/artifacts/$name" -o "$dest.new"
  got=$(sha256sum "$dest.new" | awk '{print $1}')
  if [[ $got != "$want" ]]; then
    rm -f -- "$dest.new"
    echo "checksum $name tidak cocok (manifest $want, unduhan $got)" >&2; exit 1
  fi
  return 0
}

agent_file=sky-agent
if [[ $ARCH == aarch64 ]]; then agent_file=sky-agent-arm64; fi
rc=0; fetch "$agent_file" "$BIN_DIR/sky-agent" || rc=$?
case $rc in
  0) mv -f "$BIN_DIR/sky-agent.new" "$WORK/sky-agent"; install_bin "$WORK/sky-agent" sky-agent ;;
  1) ;;
  *) exit 1 ;;
esac

# Autocomplete bash; bukan syarat agent, jadi kegagalannya tidak menghentikan pemasangan.
comp=/usr/local/share/bash-completion/completions
[[ -f /usr/share/bash-completion/bash_completion ]] || ! command -v apt-get >/dev/null ||
  DEBIAN_FRONTEND=noninteractive apt-get install -y -q --no-install-recommends bash-completion ||
  echo "autocomplete butuh paket bash-completion; pasang manual bila perlu" >&2
{ mkdir -p "$comp" && "$BIN_DIR/sky-agent" completion > "$comp/sky-agent"; } || true

echo "== konfigurasi"
install -d -m 0750 "$ETC_DIR" "$STATE_DIR" "$STATE_DIR/images" "$STATE_DIR/jailer" "$STATE_DIR/logs"
install -d -m 0700 "$STATE_DIR/agent"
if [[ ! -f "$ETC_DIR/agent.env" ]]; then
  install -m 0640 "$REPO/deploy/agent.env.example" "$ETC_DIR/agent.env"
fi
if ! cmp -s "$REPO/deploy/sky-agent.service" "$UNIT"; then
  install -m 0644 "$REPO/deploy/sky-agent.service" "$UNIT"
  CHANGED=1
fi
# Log konsol VM dihapus otomatis setelah 7 hari (systemd-tmpfiles-clean.timer).
# /run/netns dibuat tiap boot supaya unit systemd (ReadWritePaths) selalu menemukannya.
printf 'd %s/logs 0750 root root 7d\nd /run/netns 0755 root root -\n' "$STATE_DIR" > /etc/tmpfiles.d/sky-runner.conf
systemd-tmpfiles --create /etc/tmpfiles.d/sky-runner.conf
systemctl daemon-reload

if [[ ! -f $CRED ]]; then
  set -a
  # shellcheck disable=SC1091
  . "$ETC_DIR/agent.env"
  set +a
  SKY_ALLOW_HTTP=$ALLOW_HTTP "$BIN_DIR/sky-agent" register --controller "$CONTROLLER" --join "$JOIN" --name "$NAME"
fi

systemctl enable sky-agent >/dev/null
if [[ $CHANGED -eq 0 ]] && systemctl is-active -q sky-agent; then
  echo "Selesai. Agent sudah versi terbaru ($("$BIN_DIR/sky-agent" version)); tidak di-restart, VM yang berjalan tidak terganggu."
  echo "Bila baru mengubah $ETC_DIR/agent.env: sudo systemctl restart sky-agent"
  return 0
fi
systemctl restart sky-agent
sleep 2
systemctl --no-pager --lines=5 status sky-agent || true
echo "Selesai. Log: journalctl -u sky-agent -f"
echo "Host baru: buka konsol web control plane, halaman Host, lalu pilih image yang boleh dijalankan"
echo "di mesin ini. Agent baru mengunduh image (beberapa ratus MB sampai GB) setelah itu."
}

main "$@"
