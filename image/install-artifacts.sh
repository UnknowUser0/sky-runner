#!/bin/sh
# Menyalin kernel + rootfs ke /out (= /var/lib/sky-runner/images di host).
# Atomik: tulis *.new lalu rename. Versi sebelumnya disimpan sebagai *.prev untuk
# rollback. VM yang sedang berjalan tidak terpengaruh: mereka memegang hard link
# ke inode lama.
set -eu
OUT=/out
[ -d "$OUT" ] || { echo "volume $OUT tidak ada" >&2; exit 1; }

for f in vmlinux rootfs.ext4 software-list.txt; do
  cp "/artifacts/$f" "$OUT/$f.new"
  chmod 0444 "$OUT/$f.new"
  if [ -f "$OUT/$f" ]; then
    rm -f "$OUT/$f.prev"
    ln "$OUT/$f" "$OUT/$f.prev"
  fi
  mv -f "$OUT/$f.new" "$OUT/$f"
done

echo "Base image terpasang di $OUT:"
sha256sum "$OUT/vmlinux" "$OUT/rootfs.ext4"
ls -lh "$OUT/vmlinux" "$OUT/rootfs.ext4"
echo "Rollback: ganti vmlinux/rootfs.ext4 dengan file *.prev, VM baru memakai versi itu."
