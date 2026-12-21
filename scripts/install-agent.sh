#!/usr/bin/env bash
# Memasang, memperbarui, atau me-rollback host agent sky-runner sebagai systemd service.
# Mesin ini butuh KVM, tetapi TIDAK butuh Docker: sky-agent dan base image VM
# diunduh dari control plane (diverifikasi sha256).
#
#   sudo ./scripts/install-agent.sh --controller https://runner.contoh.com --join srj_...
#   sudo ./scripts/install-agent.sh            # upgrade agent + base image (host sudah terdaftar)
#   sudo ./scripts/install-agent.sh --rollback # kembali ke binary sebelumnya
#
# Opsi: --controller URL (default: dari pendaftaran sebelumnya, atau https://$SKY_DOMAIN di .env)
#       --name host-1 (default: hostname)
set -euo pipefail

FC_VERSION=v1.18.0   # dipin; ganti bersama pengujian e2e (docs/operations.md)
BIN_DIR=/usr/local/bin
ETC_DIR=/etc/sky-runner
STATE_DIR=/var/lib/sky-runner
UNIT=/etc/systemd/system/sky-agent.service

cd "$(dirname "$0")/.."
REPO=$PWD

JOIN=; CONTROLLER=; NAME=$(hostname); ROLLBACK=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --join) JOIN=${2:-}; shift 2 ;;
    --controller) CONTROLLER=${2:-}; shift 2 ;;
    --name) NAME=${2:-}; shift 2 ;;
    --rollback) ROLLBACK=1; shift ;;
    -h|--help) sed -n '2,12p' "$0"; exit 0 ;;
    *) echo "argumen tidak dikenal: $1" >&2; exit 2 ;;
  esac
done

if [[ $EUID -ne 0 ]]; then echo "Jalankan dengan sudo." >&2; exit 1; fi

install_bin() { # install_bin <sumber> <nama>: simpan versi lama sebagai <nama>.prev
  local src=$1 name=$2
  if [[ -f "$BIN_DIR/$name" ]]; then cp -p "$BIN_DIR/$name" "$BIN_DIR/$name.prev"; fi
  install -m 0755 -o root -g root "$src" "$BIN_DIR/$name.new"
  mv -f "$BIN_DIR/$name.new" "$BIN_DIR/$name"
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

echo "== preflight (agent)"
bash "$REPO/scripts/preflight.sh" --role agent

WORK=$(mktemp -d /tmp/sky-agent-install.XXXXXX)
trap 'rm -rf -- "${WORK:?}"' EXIT   # :? menolak menghapus bila variabel kosong

echo "== Firecracker $FC_VERSION"
url="https://github.com/firecracker-microvm/firecracker/releases/download/$FC_VERSION/firecracker-$FC_VERSION-x86_64.tgz"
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
# Layout tarball: release-<ver>-x86_64/{firecracker,jailer}-<ver>-x86_64 (perlu dicek ulang tiap versi)
fc_bin=$(find "$WORK/fc" -type f -name "firecracker-$FC_VERSION-x86_64" | head -1)
jl_bin=$(find "$WORK/fc" -type f -name "jailer-$FC_VERSION-x86_64" | head -1)
if [[ -z $fc_bin || -z $jl_bin ]]; then echo "binary firecracker/jailer tidak ditemukan di tarball" >&2; exit 1; fi
install_bin "$fc_bin" firecracker
install_bin "$jl_bin" jailer

# --- controller dan token untuk unduhan -------------------------------------------
CRED="$STATE_DIR/agent/credentials.json"
if [[ -f $CRED ]]; then
  [[ -n $CONTROLLER ]] || CONTROLLER=$(sed -n 's/.*"controller_url": *"\([^"]*\)".*/\1/p' "$CRED")
  TOKEN=$(sed -n 's/.*"host_token": *"\([^"]*\)".*/\1/p' "$CRED")
else
  if [[ -z $JOIN ]]; then
    echo "Host belum terdaftar. Buat token di control plane: docker compose exec controller /sky-runner host join-token" >&2
    echo "lalu jalankan: sudo $0 --controller https://<domain-control-plane> --join <token>" >&2
    exit 1
  fi
  TOKEN=$JOIN
fi
if [[ -z $CONTROLLER ]]; then
  domain=$(sed -n 's/^SKY_DOMAIN=//p' "$REPO/.env" 2>/dev/null | tr -d '"' | head -1)
  if [[ -z $domain ]]; then echo "isi --controller https://<domain-control-plane>" >&2; exit 1; fi
  CONTROLLER="https://$domain"
fi
CONTROLLER=${CONTROLLER%/}
case "$CONTROLLER" in https://*) ;; *) echo "--controller harus https:// (token dikirim lewat koneksi ini)" >&2; exit 1 ;; esac
if [[ -z $TOKEN ]]; then echo "token host tidak terbaca dari $CRED" >&2; exit 1; fi
# Token lewat file header (curl -H @file), bukan argumen: argumen terlihat di ps.
( umask 077; printf 'Authorization: Bearer %s\n' "$TOKEN" > "$WORK/auth" )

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

rc=0; fetch sky-agent "$BIN_DIR/sky-agent" || rc=$?
case $rc in
  0) mv -f "$BIN_DIR/sky-agent.new" "$WORK/sky-agent"; install_bin "$WORK/sky-agent" sky-agent ;;
  1) ;;
  *) exit 1 ;;
esac

install -d -m 0750 "$STATE_DIR" "$STATE_DIR/images"
images_ok=1
for f in vmlinux rootfs.ext4 software-list.txt; do
  dest="$STATE_DIR/images/$f"
  rc=0; fetch "$f" "$dest" || rc=$?
  case $rc in
    0) chmod 0444 "$dest.new"
       # Versi lama disimpan sebagai .prev (hard link); VM yang sedang jalan tetap memegang inode lama.
       if [[ -f $dest ]]; then rm -f -- "$dest.prev"; ln "$dest" "$dest.prev"; fi
       mv -f "$dest.new" "$dest" ;;
    1) ;;
    *) images_ok=0 ;;
  esac
done
if [[ $images_ok -eq 0 ]]; then
  echo "Base image belum dibangun di control plane: docker compose --profile build run --rm image-builder" >&2
fi

echo "== konfigurasi"
install -d -m 0750 "$ETC_DIR" "$STATE_DIR" "$STATE_DIR/images" "$STATE_DIR/jailer" "$STATE_DIR/logs"
install -d -m 0700 "$STATE_DIR/agent"
if [[ ! -f "$ETC_DIR/agent.env" ]]; then
  install -m 0640 "$REPO/deploy/agent.env.example" "$ETC_DIR/agent.env"
fi
install -m 0644 "$REPO/deploy/sky-agent.service" "$UNIT"
# Log konsol VM dihapus otomatis setelah 7 hari (systemd-tmpfiles-clean.timer).
echo "d $STATE_DIR/logs 0750 root root 7d" > /etc/tmpfiles.d/sky-runner.conf
systemctl daemon-reload

if [[ ! -f $CRED ]]; then
  set -a
  # shellcheck disable=SC1091
  . "$ETC_DIR/agent.env"
  set +a
  "$BIN_DIR/sky-agent" register --controller "$CONTROLLER" --join "$JOIN" --name "$NAME"
fi

systemctl enable sky-agent >/dev/null
if [[ ! -f "$STATE_DIR/images/vmlinux" || ! -f "$STATE_DIR/images/rootfs.ext4" ]]; then
  # Agent menolak start tanpa base image; jangan biarkan systemd restart terus-menerus.
  echo "Base image belum ada di $STATE_DIR/images. Agent terpasang tetapi belum dijalankan."
  echo "Bangun base image di control plane, lalu jalankan ulang skrip ini (tanpa --join)."
  exit 0
fi
systemctl restart sky-agent
sleep 2
systemctl --no-pager --lines=5 status sky-agent || true
echo "Selesai. Log: journalctl -u sky-agent -f"
