#!/usr/bin/env bash
# Memasang, memperbarui, atau me-rollback host agent sky-runner sebagai systemd service.
#
#   sudo ./scripts/install-agent.sh --join srj_...            # pasang + daftarkan host
#   sudo ./scripts/install-agent.sh                           # upgrade (host sudah terdaftar)
#   sudo ./scripts/install-agent.sh --rollback                # kembali ke binary sebelumnya
#
# Opsi: --controller https://runner.contoh.com (default: https://$SKY_DOMAIN dari .env)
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
    -h|--help) sed -n '2,10p' "$0"; exit 0 ;;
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

echo "== build sky-agent"
# BuildKit mengekspor binary ke folder lokal; tidak ada Docker socket yang di-mount ke container.
version=$(git -C "$REPO" describe --tags --always --dirty 2>/dev/null || echo dev)
docker build --target agent-bin --build-arg "VERSION=$version" --output "type=local,dest=$WORK/out" "$REPO"
install_bin "$WORK/out/sky-agent" sky-agent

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

if [[ ! -f "$STATE_DIR/agent/credentials.json" ]]; then
  if [[ -z $JOIN ]]; then
    echo "Host belum terdaftar. Jalankan ulang dengan --join \"\$(docker compose exec controller /sky-runner host join-token)\"" >&2
    exit 1
  fi
  if [[ -z $CONTROLLER ]]; then
    domain=$(sed -n 's/^SKY_DOMAIN=//p' "$REPO/.env" 2>/dev/null | tr -d '"' | head -1)
    if [[ -z $domain ]]; then echo "isi --controller atau SKY_DOMAIN di .env" >&2; exit 1; fi
    CONTROLLER="https://$domain"
  fi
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
  echo "Jalankan image-builder (docs/install.md), lalu: sudo systemctl start sky-agent"
  exit 0
fi
systemctl restart sky-agent
sleep 2
systemctl --no-pager --lines=5 status sky-agent || true
echo "Selesai. Log: journalctl -u sky-agent -f"
