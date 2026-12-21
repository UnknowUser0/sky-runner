#!/usr/bin/env bash
# Memasang control plane sky-runner (controller + Postgres) di mesin ini dengan
# Docker Compose. Mesin ini TIDAK butuh KVM. TLS dan domain diurus reverse proxy
# milikmu (nginx, Caddy, Traefik); controller mendengar di 127.0.0.1:8080.
# Memakai Dokploy? Lihat docs/install.md bagian Dokploy (skrip ini tidak dipakai).
# Host agent dipasang dari konsol web (Host > Tambah host).
#
#   sudo ./scripts/install-controller.sh
#   sudo ./scripts/install-controller.sh               # jalankan ulang / upgrade
#
# Opsi: --build   bangun image controller di mesin ini, bukan pull dari GHCR
#
# Yang dilakukan:
#   1. memasang Docker Engine + Compose plugin dari repo resmi Docker (bila belum ada)
#   2. membuat .env dari .env.example bila belum ada, lalu memeriksa isinya
#      (wajib hanya SKY_PUBLIC_URL)
#   3. preflight --role controller
#   4. pull image controller dari GHCR (versi SKY_VERSION) lalu docker compose up
#      (secret dibuat otomatis oleh service secrets-init)
#
# Akun super admin dan GitHub App diisi di browser setelah ini. Base image VM tidak
# disimpan di sini: setiap host agent mengunduhnya sendiri.
set -euo pipefail

cd "$(dirname "$0")/.."
REPO=$PWD

BUILD_CONTROLLER=0
while [[ $# -gt 0 ]]; do
  case "$1" in
    --build) BUILD_CONTROLLER=1; shift ;;
    -h|--help) sed -n '2,20p' "$0"; exit 0 ;;
    *) echo "argumen tidak dikenal: $1" >&2; exit 2 ;;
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
if [[ -z $(envget SKY_PUBLIC_URL) ]]; then
  echo "Isi dulu SKY_PUBLIC_URL di $REPO/.env (lihat docs/install.md), lalu jalankan ulang skrip ini." >&2
  exit 1
fi
PUBLIC_URL=$(envget SKY_PUBLIC_URL); PUBLIC_URL=${PUBLIC_URL%/}
case "$PUBLIC_URL" in
  https://*|http://localhost*|http://127.0.0.1*) ;;
  *) echo "SKY_PUBLIC_URL harus https://... (host agent dan GitHub mengirim token lewat alamat ini); http:// hanya untuk localhost" >&2; exit 1 ;;
esac
PORT=$(envget SKY_HTTP_PORT); PORT=${PORT:-8080}
BIND=$(envget SKY_HTTP_BIND); BIND=${BIND:-127.0.0.1}
# Instalasi lama (v0.2.0 ke bawah) menyimpan secret di ./secrets. Tetap dipakai
# supaya upgrade tidak membuat password database baru yang tidak cocok dengan volume.
if [[ -z $(envget SKY_SECRETS_DIR) && -s $REPO/secrets/postgres_password ]]; then
  echo "SKY_SECRETS_DIR=$REPO/secrets" >> .env
  echo "Secret lama terdeteksi di $REPO/secrets; SKY_SECRETS_DIR ditulis ke .env."
fi

# --- 3. preflight ------------------------------------------------------------
echo "== preflight (controller)"
SKY_HTTP_PORT=$PORT bash "$REPO/scripts/preflight.sh" --role controller

# --- 4. control plane --------------------------------------------------------
# Versi = SKY_VERSION di .env, atau default di docker-compose.yml (tag image controller).
VERSION=$(envget SKY_VERSION)
VERSION=${VERSION:-$(docker compose config --images | sed -n 's|.*/controller:||p' | head -1)}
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
  2. Buka $PUBLIC_URL/ di browser: buat akun super admin, lalu isi GitHub App
     (menu "GitHub App": nilai Webhook URL dan secret tinggal disalin).
  3. Host > Tambah host untuk mendapat perintah pemasangan agent sekali jalan.
EOF
