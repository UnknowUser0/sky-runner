# ADR-0003: Host agent sebagai systemd service, bukan container Compose

- Status: **diterima** (dikonfirmasi sky, 2026-12-21)
- Tanggal: 2026-12-20

## Konteks

Agent harus: menjalankan jailer sebagai root, membuat device node (`mknod /dev/kvm`, `/dev/net/tun`) di chroot, menulis ke hierarki cgroup v2 host, membuat netns dan veth, mengelola tabel nftables host, dan mengganti uid/gid ke pool uid yang berbeda per VM.

## Opsi

### A. Agent di container Compose

Kebutuhan minimum yang realistis:

- `devices: [/dev/kvm, /dev/net/tun]`
- `cap_add: [SYS_ADMIN, NET_ADMIN, MKNOD, SETUID, SETGID, CHOWN, DAC_OVERRIDE, SYS_RESOURCE]`
- akses tulis ke `/sys/fs/cgroup` host (cgroupns host atau bind mount rw)
- `network_mode: host` (agar netns/veth/nftables berada di host, bukan di netns container)
- `pid: host` atau bind mount `/var/run/netns` dengan propagation `shared`
- bind mount `/srv/jailer`, `/var/lib/sky-runner`
- seccomp/AppArmor default Docker harus dilonggarkan untuk `pivot_root`, `mount`, `unshare`

Hasilnya secara praktis setara `privileged: true` (CAP_SYS_ADMIN + host network + host cgroup), tetapi lebih sulit dibaca dan diaudit, dan rentan rusak antar-versi Docker/AppArmor. Container di sini tidak memberi isolasi yang berarti; ia hanya kemasan.

### B. Agent sebagai systemd service di host (`scripts/install-agent.sh`)

- Binary statis + unit `sky-agent.service` dengan hardening systemd yang masih memungkinkan (`ProtectHome`, `ProtectSystem=strict` + `ReadWritePaths`, `PrivateTmp`, `NoNewPrivileges` **tidak bisa** dipakai karena jailer perlu ganti uid; dicatat).
- Controller dan Postgres tetap di Compose (reverse proxy/TLS diurus operator, ADR-0005).
- Agent mendaftar ke controller dengan join token.

## Keputusan

**Opsi B.** Alasannya: agent memang komponen root yang bekerja langsung dengan kernel host; berpura-pura ia terisolasi dalam container justru menyesatkan pembaca security model. Instalasi tetap pendek:

```bash
# control plane (satu kali):
cp .env.example .env && $EDITOR .env        # SKY_PUBLIC_URL (+ POSTGRES_PASSWORD)
sudo ./scripts/install-controller.sh /path/ke/app.private-key.pem
# tiap host agent: satu perintah, disalin dari konsol web (modal "Tambah host")
```

Tadinya instalasi memakai image-builder lokal dan sejumlah perintah terpisah; sekarang base image dibangun CI dan diunduh agent (architecture §11), jadi per host cukup satu perintah.

## Konsekuensi

- (+) Hak akses agent terlihat jelas di satu unit file dan satu skrip.
- (+) Agent bisa dijalankan di host lain (multi-host) tanpa Docker sama sekali.
- (−) Satu perintah tambahan dan butuh `sudo`.
- (−) Upgrade agent tidak lewat `docker compose pull`; `install-agent.sh` juga menangani upgrade dan rollback (simpan binary versi sebelumnya).
- Kalau user tetap ingin agent di Compose, opsi A bisa disediakan sebagai profile `agent-container` dengan `privileged: true` yang dinyatakan terang-terangan di dokumen, bukan disamarkan dengan daftar capability panjang.
