#!/usr/bin/env bash
# Preflight sky-runner: cek apakah mesin ini layak menjalankan sky-runner.
#
#   sudo ./scripts/preflight.sh                 # semua (control plane + agent)
#   ./scripts/preflight.sh --role controller    # hanya control plane (tanpa KVM)
#   sudo ./scripts/preflight.sh --role agent    # hanya host agent
#
# Hasil per item: PASS / WARN / FAIL. Exit code 1 bila ada FAIL.
# Jalankan dengan sudo supaya akses /dev/kvm dan port bisa dicek dengan benar.
set -uo pipefail

ROLE=all
STATE_DIR=${SKY_STATE_DIR:-/var/lib/sky-runner}
while [[ $# -gt 0 ]]; do
  case "$1" in
    --role) ROLE=${2:-}; shift 2 ;;
    -h|--help) sed -n '2,9p' "$0"; exit 0 ;;
    *) echo "argumen tidak dikenal: $1" >&2; exit 2 ;;
  esac
done
case "$ROLE" in all|controller|agent) ;; *) echo "--role harus all|controller|agent" >&2; exit 2 ;; esac

FAILS=0; WARNS=0
if [[ -t 1 ]]; then G=$'\e[32m'; Y=$'\e[33m'; R=$'\e[31m'; N=$'\e[0m'; else G=''; Y=''; R=''; N=''; fi
pass() { printf '%sPASS%s  %s\n' "$G" "$N" "$*"; }
warn() { printf '%sWARN%s  %s\n' "$Y" "$N" "$*"; WARNS=$((WARNS + 1)); }
fail() { printf '%sFAIL%s  %s\n' "$R" "$N" "$*"; FAILS=$((FAILS + 1)); }
has()  { command -v "$1" >/dev/null 2>&1; }
want_agent()      { [[ $ROLE == all || $ROLE == agent ]]; }
want_controller() { [[ $ROLE == all || $ROLE == controller ]]; }

echo "== sky-runner preflight (role: $ROLE)"

# --- Arsitektur dan OS -------------------------------------------------------
arch=$(uname -m)
case "$arch" in
  x86_64)  pass "arsitektur x86_64 (image x64; image ARM lewat emulasi)" ;;
  aarch64) pass "arsitektur aarch64 (image ARM saja)" ;;
  *)       fail "arsitektur $arch tidak didukung (hanya x86_64 dan aarch64)" ;;
esac

os_id=; os_ver=
if [[ -r /etc/os-release ]]; then # shellcheck disable=SC1091
  . /etc/os-release; os_id=${ID:-}; os_ver=${VERSION_ID:-}; fi
case "$os_id $os_ver" in
  "debian 12")    pass "OS Debian 12 (host kernel 6.1 divalidasi Firecracker)" ;;
  "ubuntu 24.04") pass "OS Ubuntu 24.04 LTS" ;;
  *)              warn "OS '$os_id $os_ver' belum diuji; yang didukung: Ubuntu 24.04, Debian 12" ;;
esac

# --- Bukan container sistem (LXC/LXD/Proxmox CT/OpenVZ/Docker) ---------------
# Container tidak punya /dev/kvm yang layak dan isolasinya lemah untuk multi-tenant.
container=
if has systemd-detect-virt; then
  c=$(systemd-detect-virt --container 2>/dev/null) || true
  [[ -n $c && $c != none ]] && container=$c
fi
# systemd menyebut WSL "container", padahal WSL2 adalah VM Hyper-V dengan kernel sendiri.
# Dikosongkan supaya pemeriksaan di bawah tetap menangkap Docker/LXC di dalam WSL.
wsl=0
if [[ $(uname -r) == *[Mm]icrosoft* ]]; then
  wsl=1
  [[ $container == wsl ]] && container=
fi
if [[ -z $container ]]; then
  # Fallback bila systemd-detect-virt tidak ada.
  if [[ -f /.dockerenv ]]; then container=docker
  elif [[ -f /run/.containerenv ]]; then container=podman
  elif [[ -d /proc/vz && ! -d /proc/bc ]]; then container=openvz
  elif grep -qa 'container=' /proc/1/environ 2>/dev/null; then container=$(tr '\0' '\n' </proc/1/environ | sed -n 's/^container=//p')
  fi
  [[ $wsl == 1 && $container == wsl ]] && container= # init WSL sendiri memakai container=wsl
fi
if [[ -n $container ]]; then
  fail "berjalan di dalam container ($container). sky-runner TIDAK bisa berjalan di LXC/LXD/Proxmox CT/OpenVZ/Docker. Gunakan bare metal, atau VM dengan nested virtualization."
else
  if [[ $wsl == 1 ]]; then pass "WSL2 (VM Hyper-V), bukan container sistem"; else pass "bukan container sistem"; fi
fi

# --- Virtualisasi ------------------------------------------------------------
if want_agent; then
  vm=none
  if has systemd-detect-virt; then vm=$(systemd-detect-virt --vm 2>/dev/null) || vm=none; fi

  if [[ $arch == aarch64 ]]; then
    : # ARM tidak punya flag CPU untuk ini; /dev/kvm di bawah yang menentukan
  elif grep -qwE 'vmx|svm' /proc/cpuinfo; then
    pass "CPU flag $(grep -owE 'vmx|svm' /proc/cpuinfo | head -1) tersedia"
  elif [[ $vm != none ]]; then
    fail "terdeteksi VM ($vm) tanpa flag vmx/svm: nested virtualization MATI. Aktifkan di hypervisor (lihat docs/install.md)."
  else
    fail "CPU flag vmx/svm tidak ada: aktifkan VT-x/AMD-V di BIOS/UEFI"
  fi

  if [[ ! -e /dev/kvm ]]; then
    if [[ $vm != none ]]; then
      fail "/dev/kvm tidak ada di VM ($vm): nested virtualization mati atau modul kvm belum dimuat"
    else
      fail "/dev/kvm tidak ada: muat modul kvm_intel/kvm_amd (modprobe) dan pastikan virtualisasi aktif di BIOS"
    fi
  elif ( exec 3<>/dev/kvm ) 2>/dev/null; then
    pass "/dev/kvm ada dan bisa dibuka read-write"
  else
    fail "/dev/kvm ada tetapi tidak bisa dibuka (jalankan dengan sudo, atau cek izin grup kvm)"
  fi

  if [[ $wsl == 1 ]]; then
    warn "berjalan di WSL2: cocok untuk uji coba atau kapasitas tambahan. Agent mati bila Windows tidur, restart, atau menghentikan WSL (lihat docs/install.md §6.6)."
  elif [[ $vm != none ]]; then
    # Kita di dalam VM: /dev/kvm yang berfungsi di sini berarti nested virt aktif.
    if [[ -e /dev/kvm ]] && { [[ $arch == aarch64 ]] || grep -qwE 'vmx|svm' /proc/cpuinfo; }; then
      warn "berjalan di VM ($vm) dengan nested virtualization aktif. Didukung, tetapi boot VM dan I/O lebih lambat daripada bare metal (lihat docs/install.md)."
    fi
  else
    pass "bare metal (tidak terdeteksi hypervisor)"
  fi

  if [[ -e /dev/net/tun ]]; then pass "/dev/net/tun ada"; else fail "/dev/net/tun tidak ada (modprobe tun)"; fi
  if has nft; then pass "nftables (nft) terpasang"; else fail "nft tidak ada: apt install nftables"; fi
  if has ip; then pass "iproute2 (ip) terpasang"; else fail "ip tidak ada: apt install iproute2"; fi
  if has mkfs.ext4; then pass "mkfs.ext4 terpasang"; else fail "mkfs.ext4 tidak ada: apt install e2fsprogs"; fi
  # systemctl bisa terpasang tanpa systemd berjalan (WSL tanpa systemd=true).
  if [[ -d /run/systemd/system ]]; then pass "systemd berjalan (agent adalah systemd service)"
  elif [[ $wsl == 1 ]]; then fail "systemd belum aktif di WSL: isi [boot] systemd=true di /etc/wsl.conf, lalu jalankan 'wsl --shutdown' di Windows"
  else fail "systemd tidak berjalan: agent butuh systemd (ADR-0003)"; fi
fi

# --- Kernel ------------------------------------------------------------------
kver=$(uname -r); kmaj=${kver%%.*}; rest=${kver#*.}; kmin=${rest%%[.-]*}
if (( kmaj < 5 || (kmaj == 5 && kmin < 10) )); then
  fail "kernel $kver terlalu lama (minimal 5.10)"
elif [[ "$kmaj.$kmin" == 5.10 || "$kmaj.$kmin" == 6.1 || "$kmaj.$kmin" == 6.18 ]]; then
  pass "kernel $kver (host kernel yang divalidasi Firecracker)"
else
  warn "kernel $kver tidak ada di daftar host kernel yang divalidasi Firecracker (5.10, 6.1, 6.18). Biasanya berjalan, tetapi status best effort."
fi

if [[ $(stat -fc %T /sys/fs/cgroup 2>/dev/null) == cgroup2fs ]]; then
  pass "cgroups v2 (unified)"
else
  fail "cgroups v2 tidak aktif: jailer memakai --cgroup-version 2. Boot dengan systemd.unified_cgroup_hierarchy=1"
fi

# --- Docker (control plane) --------------------------------------------------
if want_controller; then
  if has docker && docker version --format '{{.Server.Version}}' >/dev/null 2>&1; then
    pass "Docker Engine $(docker version --format '{{.Server.Version}}' 2>/dev/null)"
  elif has docker; then
    fail "Docker CLI ada tetapi daemon tidak bisa dihubungi (jalankan dengan sudo atau start docker)"
  else
    fail "Docker tidak terpasang (https://docs.docker.com/engine/install/)"
  fi
  if has docker && docker compose version >/dev/null 2>&1; then
    pass "Docker Compose plugin $(docker compose version --short 2>/dev/null)"
  else
    fail "Docker Compose plugin tidak ada (paket docker-compose-plugin)"
  fi

  # TLS diurus reverse proxy milikmu; controller hanya butuh satu port lokal.
  port=${SKY_HTTP_PORT:-8080}
  if has ss; then
    ours=
    has docker && ours=$(docker ps --filter "publish=$port" --format '{{.Names}}' 2>/dev/null)
    if [[ -n $(ss -Hltn "sport = :$port" 2>/dev/null) && $ours != *controller* ]]; then
      fail "port $port sudah dipakai proses lain (ubah SKY_HTTP_PORT di .env)"
    else
      pass "port $port untuk controller"
    fi
  else
    warn "ss tidak ada; port $port tidak dicek"
  fi
fi

# --- Sumber daya -------------------------------------------------------------
mem_gib=$(awk '/MemTotal/ {printf "%d", $2/1024/1024}' /proc/meminfo)
if (( mem_gib < 4 )); then fail "RAM ${mem_gib} GiB (minimal 4 GiB)"
elif want_agent && (( mem_gib < 16 )); then warn "RAM ${mem_gib} GiB: cukup untuk sedikit VM kecil; disarankan ≥ 16 GiB"
else pass "RAM ${mem_gib} GiB"; fi

cpus=$(nproc)
if want_agent && (( cpus < 4 )); then warn "$cpus vCPU: sangat terbatas (2 dicadangkan untuk host)"; else pass "$cpus CPU"; fi

check_dir=$STATE_DIR
while [[ ! -d $check_dir ]]; do check_dir=$(dirname "$check_dir"); done
free_gib=$(df -BG --output=avail "$check_dir" | tail -1 | tr -dc '0-9')
if (( free_gib < 20 )); then fail "disk bebas di $check_dir ${free_gib} GiB (minimal 20 GiB)"
elif want_agent && (( free_gib < 100 )); then warn "disk bebas ${free_gib} GiB di $check_dir; disarankan ≥ 100 GiB (image + scratch per job)"
else pass "disk bebas ${free_gib} GiB di $check_dir"; fi

echo
if (( FAILS > 0 )); then
  echo "${R}Preflight GAGAL${N}: $FAILS FAIL, $WARNS WARN. Perbaiki item FAIL sebelum lanjut."
  exit 1
fi
echo "${G}Preflight OK${N}: 0 FAIL, $WARNS WARN."
