#!/usr/bin/env bash
# Dijalankan DI HOST setelah job selesai: memastikan tidak ada sisa VM.
#   sudo ./scripts/check-host-clean.sh
# Abaikan VM yang memang sedang berjalan (lihat `docker compose exec controller /sky-runner ...`).
set -uo pipefail
STATE_DIR=${SKY_STATE_DIR:-/var/lib/sky-runner}
FAILS=0
check() { # check <deskripsi> <output perintah>
  if [[ -n $2 ]]; then echo "SISA  $1:"; printf '      %s\n' "$2"; FAILS=$((FAILS + 1)); else echo "BERSIH $1"; fi
}

check "netns sr-*" "$(ip netns list 2>/dev/null | grep '^sr-' || true)"
check "interface srh*" "$(ip -o link show 2>/dev/null | awk -F': ' '{print $2}' | grep '^srh' || true)"
check "proses firecracker" "$(pgrep -a firecracker || true)"
check "chroot jailer" "$(find "$STATE_DIR/jailer" -mindepth 2 -maxdepth 2 -name 'sr-*' 2>/dev/null || true)"
check "scratch disk" "$(find "$STATE_DIR/jailer" -name 'scratch.ext4' 2>/dev/null || true)"
check "cgroup VM" "$(find /sys/fs/cgroup -maxdepth 6 -type d -name 'sr-*' 2>/dev/null || true)"
check "elemen nftables vm_addrs" "$(nft list set inet sky_runner vm_addrs 2>/dev/null | grep -o '"srh[0-9]*" \. [0-9.]*' || true)"

echo
if (( FAILS > 0 )); then echo "Ada $FAILS jenis sisa sumber daya."; exit 1; fi
echo "Host bersih: tidak ada tap, disk, proses, atau cgroup VM yang tersisa."
