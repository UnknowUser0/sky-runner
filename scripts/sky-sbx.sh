#!/bin/sh
# Memasang sky-sbx di Linux dan macOS:
#   curl -fsSL https://runner.skyxserver.com/sky-sbx.sh | sh
# Debian dan Ubuntu: lewat apt, jadi ikut diperbarui oleh `apt upgrade`. Lainnya: satu berkas program.
set -eu

SERVER=https://runner.skyxserver.com # diganti konsol yang menyajikan skrip ini
REL=${SKY_SBX_RELEASE:-https://github.com/UnknowUser0/sky-runner/releases/latest/download}

die() { echo "sky-sbx: $*" >&2; exit 1; }

root() {
  if [ "$(id -u)" = 0 ]; then "$@"; else sudo "$@"; fi
}

install_apt() {
  echo "Memasang lewat apt..."
  curl -fsSL -o "$tmp/key" "$REL/sky-sbx.asc"
  echo "deb [signed-by=/etc/apt/keyrings/sky-sbx.asc] $REL ./" > "$tmp/list"
  root install -d -m 0755 /etc/apt/keyrings
  root install -m 0644 "$tmp/key" /etc/apt/keyrings/sky-sbx.asc
  root install -m 0644 "$tmp/list" /etc/apt/sources.list.d/sky-sbx.list
  root apt-get update -qq -o Dir::Etc::sourcelist=sources.list.d/sky-sbx.list -o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0
  root apt-get install -y -qq sky-sbx
}

install_binary() {
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    aarch64 | arm64) arch=arm64 ;;
    *) die "prosesor $(uname -m) belum didukung" ;;
  esac
  f=sky-sbx-$os-$arch
  echo "Mengunduh $f..."
  curl -fsSL -o "$tmp/$f" "$REL/$f"
  curl -fsSL -o "$tmp/sums" "$REL/SHA256SUMS"
  want=$(awk -v f="$f" '$2 == f || $2 == "*" f { print $1 }' "$tmp/sums")
  if command -v sha256sum >/dev/null; then got=$(sha256sum "$tmp/$f"); else got=$(shasum -a 256 "$tmp/$f"); fi
  if [ -z "$want" ] || [ "${got%% *}" != "$want" ]; then die "checksum $f tidak cocok; coba lagi"; fi
  dir=/usr/local/bin
  if [ -w "$dir" ]; then
    install -m 0755 "$tmp/$f" "$dir/sky-sbx"
  elif [ "$(id -u)" = 0 ] || command -v sudo >/dev/null; then
    root install -d -m 0755 "$dir"
    root install -m 0755 "$tmp/$f" "$dir/sky-sbx"
  else
    dir=$HOME/.local/bin
    mkdir -p "$dir"
    install -m 0755 "$tmp/$f" "$dir/sky-sbx"
    case ":$PATH:" in *":$dir:"*) ;; *) echo "Tambahkan $dir ke PATH Anda." ;; esac
  fi
}

# Di dalam fungsi supaya unduhan yang terpotong tidak menjalankan separuh skrip.
main() {
  command -v curl >/dev/null || die "butuh curl"
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in linux | darwin) ;; *) die "sistem $os belum didukung; di Windows pakai $SERVER/sky-sbx.ps1" ;; esac
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  if command -v apt-get >/dev/null && { [ "$(id -u)" = 0 ] || command -v sudo >/dev/null; } &&
    curl -fsSL -o /dev/null "$REL/InRelease" 2>/dev/null; then
    install_apt
  else
    install_binary
  fi
  command -v ssh >/dev/null || echo "Pasang juga OpenSSH (paket openssh-client)."
  if [ "$SERVER" = https://runner.skyxserver.com ]; then login="sky-sbx login"; else login="sky-sbx login --server $SERVER"; fi
  printf '\nsky-sbx terpasang. Langkah berikutnya:\n  %s\n  sky-sbx list\n' "$login"
}
main
