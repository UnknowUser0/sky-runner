#!/usr/bin/env bash
# Memasang control plane sky-runner (controller + Postgres) di mesin ini dengan
# Docker Compose. Mesin ini TIDAK butuh KVM. TLS dan domain diurus reverse proxy
# milikmu (nginx, Caddy, Traefik); controller mendengar di 127.0.0.1:8080.
# Memakai Dokploy? Lihat docs/install.md bagian Dokploy (skrip ini tidak dipakai).
# Host agent dipasang dari konsol web (Host > Tambah host).
#
#   sudo ./scripts/install-controller.sh /path/ke/github-app.private-key.pem
#   sudo ./scripts/install-controller.sh               # jalankan ulang / upgrade
#
# Opsi: --build   bangun image controller di mesin ini, bukan pull dari GHCR
#
# Yang dilakukan:
#   1. memasang Docker Engine + Compose plugin dari repo resmi Docker (bila belum ada)
#   2. membuat .env dari .env.example bila belum ada, lalu memeriksa isinya
#      (wajib: SKY_VERSION, SKY_PUBLIC_URL, GITHUB_APP_ID)
#   3. preflight --role controller
#   4. membuat secret (scripts/init-secrets.sh)
#   5. pull image controller dari GHCR (versi SKY_VERSION) lalu docker compose up
#
# Base image VM tidak disimpan di sini: setiap host agent mengunduhnya sendiri.
set -euo pipefail

cd "$(dirname "$0")/.."
REPO=$PWD

PEM=; BUILD_CONTROLLER=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --build) BUILD_CONTROLLER=1; shift ;;
    -h|--help) sed -n '2,20p' "$0"; exit 0 ;;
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

# --- 2. .env -----------------------------------------------------------------
if [[ ! -f .env ]]; then
  install -m 0600 .env.example .env
  echo "File .env dibuat dari .env.example."
fi
envget() { sed -n "s/^$1=//p" .env | tail -1 | tr -d '"'; }
missing=()
for k in SKY_VERSION SKY_PUBLIC_URL GITHUB_APP_ID; do
  [[ -n $(envget "$k") ]] || missing+=("$k")
done
if (( ${#missing[@]} > 0 )); then
  echo "Isi dulu di $REPO/.env: ${missing[*]} (lihat docs/install.md), lalu jalankan ulang skrip ini." >&2
  exit 1
fi
PUBLIC_URL=$(envget SKY_PUBLIC_URL); PUBLIC_URL=${PUBLIC_URL%/}
case "$PUBLIC_URL" in
  https://*) ;;
  *) echo "SKY_PUBLIC_URL harus https://... (GitHub dan host agent mengirim secret lewat alamat ini)" >&2; exit 1 ;;
esac
PORT=$(envget SKY_HTTP_PORT); PORT=${PORT:-8080}
BIND=$(envget SKY_HTTP_BIND); BIND=${BIND:-127.0.0.1}
SECRETS_DIR=$(envget SKY_SECRETS_DIR); SECRETS_DIR=${SECRETS_DIR:-$REPO/secrets}

# --- 3. preflight ------------------------------------------------------------
echo "== preflight (controller)"
SKY_HTTP_PORT=$PORT bash "$REPO/scripts/preflight.sh" --role controller

# --- 4. secret ---------------------------------------------------------------
if [[ -n $PEM ]]; then
  SKY_SECRETS_DIR=$SECRETS_DIR bash "$REPO/scripts/init-secrets.sh" "$PEM"
else
  SKY_SECRETS_DIR=$SECRETS_DIR bash "$REPO/scripts/init-secrets.sh"
fi

# --- 5. control plane --------------------------------------------------------
VERSION=$(envget SKY_VERSION)
BUILD=(docker compose -f docker-compose.yml -f docker-compose.build.yml)
echo "== image controller ($VERSION)"
if [[ $BUILD_CONTROLLER -eq 1 || $VERSION == *dev* ]]; then
  "${BUILD[@]}" build controller
elif ! docker compose pull controller; then
  echo "Image controller $VERSION belum ada di registry; membangun di mesin ini."
  "${BUILD[@]}" build controller
fi
docker compose up -d --wait --remove-orphans # --remove-orphans: membuang container caddy dari versi lama
docker compose ps
docker compose exec -T controller /sky-runner doctor || true # FAIL "host agent" wajar sebelum agent dipasang
if curl -fsS -o /dev/null "http://$BIND:$PORT/healthz" 2>/dev/null; then
  echo "== controller menjawab di http://$BIND:$PORT"
else
  echo "PERINGATAN: http://$BIND:$PORT/healthz tidak menjawab dari host ini." >&2
fi

cat <<EOF

Control plane berjalan di http://$BIND:$PORT (tanpa TLS).

Langkah berikutnya:
  1. Arahkan reverse proxy (dengan TLS) untuk $PUBLIC_URL ke http://$BIND:$PORT.
     Contoh nginx dan Caddy ada di docs/install.md.
  2. Webhook GitHub App: $PUBLIC_URL/webhook
  3. Buka konsol web $PUBLIC_URL/ (password: sudo cat $SECRETS_DIR/dashboard_password),
     lalu Host > Tambah host untuk mendapat perintah pemasangan agent sekali jalan.
EOF
