#!/usr/bin/env bash
# Memasang control plane sky-runner (Caddy + controller + Postgres) di mesin ini.
# Mesin ini TIDAK butuh KVM. Host agent dipasang terpisah di mesin ber-KVM
# dengan scripts/install-agent.sh.
#
#   sudo ./scripts/install-controller.sh /path/ke/github-app.private-key.pem
#   sudo ./scripts/install-controller.sh               # jalankan ulang / upgrade
#
# Opsi: --no-image   jangan bangun base image VM (kernel + rootfs) sekarang
#
# Yang dilakukan:
#   1. memasang Docker Engine + Compose plugin dari repo resmi Docker (bila belum ada)
#   2. preflight --role controller
#   3. membuat .env dari .env.example bila belum ada, lalu memeriksa isinya
#   4. membuat secret (scripts/init-secrets.sh)
#   5. docker compose up (menunggu semua service healthy)
#   6. membangun base image VM untuk diunduh host agent (lama: kompilasi kernel)
set -euo pipefail

cd "$(dirname "$0")/.."
REPO=$PWD

PEM=; BUILD_IMAGE=1
while [[ $# -gt 0 ]]; do
  case "$1" in
    --no-image) BUILD_IMAGE=0; shift ;;
    -h|--help) sed -n '2,17p' "$0"; exit 0 ;;
    -*) echo "argumen tidak dikenal: $1" >&2; exit 2 ;;
    *) PEM=$1; shift ;;
  esac
done

if [[ $EUID -ne 0 ]]; then echo "Jalankan dengan sudo." >&2; exit 1; fi

# --- 1. Docker ---------------------------------------------------------------
install_docker() {
  # Mengikuti https://docs.docker.com/engine/install/ (repo apt resmi Docker).
  # shellcheck disable=SC1091
  . /etc/os-release
  local distro=${ID:-} suite
  case "$distro" in
    debian) suite=$VERSION_CODENAME ;;
    ubuntu) suite=${UBUNTU_CODENAME:-$VERSION_CODENAME} ;;
    *) echo "Pemasangan Docker otomatis hanya untuk Debian/Ubuntu. Pasang manual: https://docs.docker.com/engine/install/" >&2; exit 1 ;;
  esac
  apt-get update -q
  apt-get install -y -q ca-certificates curl
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL "https://download.docker.com/linux/$distro/gpg" -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  cat > /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/$distro
Suites: $suite
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
  apt-get update -q
  apt-get install -y -q docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
  systemctl enable --now docker
}

if docker compose version >/dev/null 2>&1 && docker version --format '{{.Server.Version}}' >/dev/null 2>&1; then
  echo "== Docker sudah terpasang: $(docker version --format '{{.Server.Version}}')"
else
  echo "== memasang Docker Engine + Compose plugin"
  install_docker
fi

# --- 2. preflight ------------------------------------------------------------
echo "== preflight (controller)"
bash "$REPO/scripts/preflight.sh" --role controller

# --- 3. .env -----------------------------------------------------------------
if [[ ! -f .env ]]; then
  install -m 0600 .env.example .env
  echo "File .env dibuat dari .env.example."
fi
missing=()
for k in SKY_DOMAIN ACME_EMAIL GITHUB_APP_ID; do
  v=$(sed -n "s/^$k=//p" .env | tail -1 | tr -d '"')
  [[ -n $v ]] || missing+=("$k")
done
if (( ${#missing[@]} > 0 )); then
  echo "Isi dulu di $REPO/.env: ${missing[*]} (lihat docs/install.md), lalu jalankan ulang skrip ini." >&2
  exit 1
fi

# --- 4. secret ---------------------------------------------------------------
if [[ -n $PEM ]]; then
  bash "$REPO/scripts/init-secrets.sh" "$PEM"
else
  bash "$REPO/scripts/init-secrets.sh"
fi

# --- 5. control plane --------------------------------------------------------
echo "== docker compose up"
docker compose up -d --build --wait
docker compose ps
docker compose exec -T controller /sky-runner doctor || true # FAIL "host agent" wajar sebelum agent dipasang

# --- 6. base image VM --------------------------------------------------------
if [[ $BUILD_IMAGE -eq 1 ]]; then
  echo "== base image VM (kernel + rootfs); build pertama mengompilasi kernel dan butuh waktu"
  docker compose --profile build build image-builder
  docker compose --profile build run --rm image-builder
else
  echo "Base image dilewati (--no-image). Host agent butuh image ini; bangun nanti dengan:"
  echo "  docker compose --profile build run --rm image-builder"
fi

domain=$(sed -n 's/^SKY_DOMAIN=//p' .env | tail -1 | tr -d '"')
cat <<EOF

Control plane siap di https://$domain
Webhook GitHub App: https://$domain/webhook
Dashboard:          https://$domain/dashboard (user admin, password: sudo cat $REPO/secrets/dashboard_password)

Pasang host agent di mesin ber-KVM (token berlaku 1 jam, sekali pakai):
  docker compose exec controller /sky-runner host join-token
  # di mesin agent:
  git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
  sudo ./scripts/install-agent.sh --controller https://$domain --join <token>
EOF
