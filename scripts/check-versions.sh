#!/usr/bin/env bash
# Menjaga supaya VERSION agent dan base image ikut naik saat isinya berubah (CI, di PR):
#   ./scripts/check-versions.sh <commit-pembanding>
# Tanpa ini host tidak tahu ada agent atau base image baru.
# shellcheck disable=SC2317,SC2329 # fungsi di bawah dipanggil lewat argumen check()
set -euo pipefail
base=${1:?pemakaian: check-versions.sh <commit-pembanding>}
cd "$(git rev-parse --show-toplevel)"
tmp=$(mktemp -d); trap 'rm -rf -- "${tmp:?}"' EXIT
mkdir "$tmp/base"; git archive "$base" | tar -x -C "$tmp/base"

build() { # build <direktori sumber> <perintah> <hasil>
  (cd "$1" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$3" "./cmd/$2")
}
# Membandingkan binary, bukan daftar file: dependensi dan versi Go ikut terhitung.
changed_bin() { build "$tmp/base" "$1" "$tmp/$1.old"; build . "$1" "$tmp/$1.new"; ! cmp -s "$tmp/$1.old" "$tmp/$1.new"; }
changed_image() {
  # Komentar diabaikan, kecuali di config kernel ("# CONFIG_X is not set" berarti sesuatu).
  [[ -n $(git diff --name-only -G'^[[:space:]]*[^#[:space:]]' "$base" -- image ':!image/VERSION' ':!*.md') ]] ||
    [[ -n $(git diff --name-only "$base" -- image/kernel) ]] || changed_bin sky-guest
}

fails=0
check() { # check <nama> <file VERSION> <fungsi yang benar bila isinya berubah> [argumen]
  local name=$1 file=$2; shift 2
  if [[ ! -f $tmp/base/$file ]]; then echo "$name: $file baru, dilewati"
  elif ! cmp -s "$tmp/base/$file" "$file"; then echo "$name: $(cat "$tmp/base/$file") -> $(cat "$file")"
  elif "$@"; then echo "::error file=$file::$name berubah tetapi $file masih $(cat "$file"). Naikkan versinya."; fails=1
  else echo "$name: tidak berubah ($(cat "$file"))"; fi
}
check "agent" cmd/sky-agent/VERSION changed_bin sky-agent
check "base image" image/VERSION changed_image
exit $fails
