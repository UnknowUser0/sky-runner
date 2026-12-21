# Uji e2e (butuh KVM, manual)

Uji ini tidak berjalan di CI biasa karena butuh `/dev/kvm`. Jalankan manual di host bare metal (atau VM dengan nested virtualization) yang sudah dipasang sesuai `docs/install.md`.

## Langkah

1. Pasang sky-runner di host uji sampai `systemctl status sky-agent` aktif.
2. Di repo **uji** (bukan repo ini) yang App sky-runner-nya terpasang, salin [`workflow.yml`](workflow.yml) ke `.github/workflows/sky-runner-e2e.yml`.
3. Jalankan workflow dari tab Actions (**Run workflow**).
4. Selama job berjalan, di host:
   ```bash
   journalctl -u sky-agent -f                      # claim, booting, ready
   docker compose logs -f controller               # queued, in_progress, completed
   tail -f /var/lib/sky-runner/logs/sr-*.log       # konsol guest
   ```
5. Setelah job selesai (± 1 menit untuk heartbeat):
   ```bash
   sudo ./scripts/check-host-clean.sh
   ```

## Kriteria lulus

| Kriteria (README) | Cara cek |
|---|---|
| Job `runs-on: sky-runner-medium` sukses | Status job hijau di GitHub |
| `docker build` dan `docker run` di job berhasil tanpa Docker host | Langkah "Docker build dan run" hijau; `verify-isolation.sh` memastikan daemon milik VM |
| VM tidak menjangkau host, VM lain, jaringan privat, metadata | Langkah "Uji isolasi" hijau |
| VM terhapus setelah job | `check-host-clean.sh` exit 0 |
| Antar-tenant | Ulangi dengan dua instalasi App (dua org/akun) bersamaan; jalankan `verify-isolation.sh` di keduanya. Alamat tetangga di skrip menunjuk VM berikutnya di pool |

Catat versi kernel host, versi Firecracker, dan hasilnya di PR yang mengubah agent/guest.
