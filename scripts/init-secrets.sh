#!/usr/bin/env bash
# Membuat file secret untuk docker-compose.yml dengan pemilik dan mode yang benar.
#
#   sudo ./scripts/init-secrets.sh /path/ke/github-app.private-key.pem
#   sudo SKY_SECRETS_DIR=/etc/sky-runner/secrets ./scripts/init-secrets.sh app.pem   # mis. untuk Dokploy
#
# - postgres_password dan controller_db_password berisi nilai yang SAMA, tetapi
#   dimiliki uid berbeda (postgres = 999, controller = 65532) supaya masing-masing
#   bisa dibaca dengan mode 0400. Compose (non-swarm) memasang secret sebagai bind
#   mount, jadi pemilik dan mode file host yang berlaku di dalam container.
# - webhook_secret dibuat acak; salin nilainya ke pengaturan webhook GitHub App.
# - Aman dijalankan ulang: secret yang sudah ada tidak ditimpa, hanya diperbaiki
#   pemilik dan modenya. Private key selalu disalin ulang bila argumen diberikan.
set -euo pipefail

PG_UID=999         # user "postgres" di image postgres:*-bookworm (perlu dicek ulang bila ganti image)
CONTROLLER_UID=65532
GRAFANA_UID=472    # user "grafana" di image grafana/grafana (perlu dicek ulang bila ganti image)

cd "$(dirname "$0")/.."
SECRETS_DIR=${SKY_SECRETS_DIR:-$PWD/secrets}
case "$SECRETS_DIR" in /*) ;; *) SECRETS_DIR="$PWD/$SECRETS_DIR" ;; esac

if [[ $EUID -ne 0 ]]; then
  echo "Jalankan dengan sudo: pemilik file harus diubah ke uid container." >&2
  exit 1
fi

umask 077
mkdir -p "$SECRETS_DIR"

gen() { head -c 32 /dev/urandom | base64 | tr -d '/+=\n' | head -c 40; }

if [[ ! -s "$SECRETS_DIR/postgres_password" ]]; then
  gen > "$SECRETS_DIR/postgres_password"
fi
cp "$SECRETS_DIR/postgres_password" "$SECRETS_DIR/controller_db_password"

new_webhook=0
if [[ ! -s "$SECRETS_DIR/webhook_secret" ]]; then
  gen > "$SECRETS_DIR/webhook_secret"
  new_webhook=1
fi

# Password dashboard (user "admin") dan Grafana; dibuat sekali, tampilkan dengan sudo cat.
for f in dashboard_password grafana_admin_password; do
  [[ -s "$SECRETS_DIR/$f" ]] || gen > "$SECRETS_DIR/$f"
done

if [[ $# -ge 1 ]]; then
  if ! grep -q "BEGIN RSA PRIVATE KEY\|BEGIN PRIVATE KEY" "$1"; then
    echo "File $1 bukan private key PEM GitHub App." >&2
    exit 1
  fi
  cp "$1" "$SECRETS_DIR/github_app_private_key"
fi
if [[ ! -s "$SECRETS_DIR/github_app_private_key" ]]; then
  echo "Private key GitHub App belum ada. Jalankan: sudo $0 /path/ke/app.pem" >&2
  exit 1
fi

chown "$PG_UID:$PG_UID" "$SECRETS_DIR/postgres_password"
chown "$CONTROLLER_UID:$CONTROLLER_UID" \
  "$SECRETS_DIR/controller_db_password" "$SECRETS_DIR/webhook_secret" "$SECRETS_DIR/github_app_private_key" \
  "$SECRETS_DIR/dashboard_password"
chown "$GRAFANA_UID:$GRAFANA_UID" "$SECRETS_DIR/grafana_admin_password"
chmod 0400 "$SECRETS_DIR"/postgres_password "$SECRETS_DIR"/controller_db_password \
  "$SECRETS_DIR"/webhook_secret "$SECRETS_DIR"/github_app_private_key \
  "$SECRETS_DIR"/dashboard_password "$SECRETS_DIR"/grafana_admin_password
chmod 0755 "$SECRETS_DIR"

echo "Secret siap di $SECRETS_DIR (mode 0400)."
if [[ $new_webhook -eq 1 ]]; then
  echo
  echo "Webhook secret baru dibuat. Tempel nilai ini ke GitHub App > Webhook secret:"
  echo "  sudo cat $SECRETS_DIR/webhook_secret"
fi
echo "Password konsol web: sudo cat $SECRETS_DIR/dashboard_password"
echo "Setelah ini, hapus salinan .pem yang kamu unduh dari GitHub."
