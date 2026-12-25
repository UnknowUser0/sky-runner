# Base image sky-runner: kernel + rootfs guest microVM.
#
# Dibangun pipeline rilis (.github/workflows/ci.yml, job base-image) menjadi aset GitHub Release;
# host agent mengunduhnya sendiri. Tidak ada service Compose untuk ini.
# Build manual (mis. base image kustom, lihat docs/install.md):
#   docker buildx build -f image/Dockerfile --target artifacts --output type=local,dest=out .
#
# Tambahkan --build-arg OS=debian untuk rootfs Debian.
# Tambahkan --platform linux/amd64,linux/arm64 untuk membangun x64 dan ARM sekaligus.
# Kernel ARM dikompilasi silang; hanya rootfs ARM yang berjalan lewat emulasi BuildKit.
#
# Semua langkah berjalan di dalam `docker build` (BuildKit). Tidak ada container
# yang me-mount Docker socket. Build pertama memakan waktu (kompilasi kernel);
# berikutnya memakai cache layer.

# Rootfs guest: --build-arg OS=ubuntu (bawaan) atau OS=debian. Kernel dan emulatornya sama.
ARG OS=ubuntu
ARG UBUNTU_IMAGE=ubuntu:resolute-20261123
ARG DEBIAN_IMAGE=debian:trixie-20261218
# Hanya untuk mengompilasi kernel dan membuat ext4; tidak ikut ke guest.
ARG BUILD_IMAGE=ubuntu:noble-20261214
ARG TARGETARCH

# --- init guest (Go statis) -------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.5-bookworm AS guest-init
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/sky-guest ./cmd/sky-guest
RUN for a in amd64 arm64; do CGO_ENABLED=0 GOARCH=$a go build -trimpath -ldflags="-s -w" -o /out/sky-guest-$a ./cmd/sky-guest || exit 1; done

# --- kernel guest -----------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${BUILD_IMAGE} AS kernel
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
# LTS 6.1: guest kernel yang divalidasi Firecracker (docs/kernel-policy.md).
# Perbarui ke rilis 6.1.y terbaru secara berkala (perlu dicek ulang tiap rilis).
ARG KERNEL_VERSION=6.1.196
ARG FC_VERSION=v1.18.0
RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential bc bison flex libelf-dev libssl-dev \
      curl ca-certificates xz-utils python3 gcc-aarch64-linux-gnu \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /build
# Satu RUN: unduh, verifikasi, kompilasi, simpan vmlinux, buang seluruh source tree.
# Layer hasilnya hanya berisi vmlinux (kecil, murah di-cache). Config dasar dari repo
# Firecracker pada tag yang sama dengan binary host.
# ponytail: checksum diambil dari sha256sums.asc kernel.org lewat TLS tanpa verifikasi
# tanda tangan GPG -> tambahkan `gpg --verify` dengan kunci Greg KH bila dibutuhkan.
COPY image/kernel/sky-runner.config /tmp/sky-runner.config
ARG TARGETARCH
# Firecracker mem-boot ELF vmlinux di x86 dan Image di ARM; keduanya disimpan sebagai "vmlinux".
RUN set -e \
 && case "${TARGETARCH:-amd64}" in \
      amd64) fc=x86_64; mk=(make ARCH=x86_64); img=vmlinux ;; \
      arm64) fc=aarch64; mk=(make ARCH=arm64 CROSS_COMPILE=aarch64-linux-gnu-); img=arch/arm64/boot/Image ;; \
      *) exit 1 ;; esac \
 && curl -fsSLO "https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-${KERNEL_VERSION}.tar.xz" \
 && curl -fsSL -o sha256sums.asc "https://cdn.kernel.org/pub/linux/kernel/v6.x/sha256sums.asc" \
 && grep " linux-${KERNEL_VERSION}.tar.xz\$" sha256sums.asc | sha256sum -c - \
 && tar -xf "linux-${KERNEL_VERSION}.tar.xz" \
 && curl -fsSL -o base.config \
      "https://raw.githubusercontent.com/firecracker-microvm/firecracker/${FC_VERSION}/resources/guest_configs/microvm-kernel-ci-${fc}-6.1.config" \
 && cd "linux-${KERNEL_VERSION}" \
 && cp ../base.config .config \
 && scripts/kconfig/merge_config.sh -m .config /tmp/sky-runner.config \
 && "${mk[@]}" olddefconfig \
 && "${mk[@]}" -j"$(nproc)" "$(basename "$img")" \
 && { [ "$img" != vmlinux ] || strip --strip-debug vmlinux; } \
 && cp "$img" /vmlinux \
 && echo "linux ${KERNEL_VERSION} (firecracker ${FC_VERSION} guest config + image/kernel/sky-runner.config)" > /kernel-version.txt \
 && cd / && rm -rf /build /tmp/sky-runner.config

# --- rootfs guest -----------------------------------------------------------
FROM ${UBUNTU_IMAGE} AS base-ubuntu
FROM ${DEBIAN_IMAGE} AS base-debian
FROM base-${OS} AS rootfs
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG RUNNER_VERSION=2.339.1
ARG RUNNER_SHA256_AMD64=54f810059f43463d2caf9d57fec2fc04fab8f57fd207c6d77be57ff7f07ba11f
ARG RUNNER_SHA256_ARM64=e281e58381a03c67a5f4387b0323ac57c879e24872a46e14570b1ef0690f49d0
# Dipakai hanya di sandbox, untuk membagikan port HTTP.
ARG CLOUDFLARED_VERSION=2026.12.2
ARG CLOUDFLARED_SHA256_AMD64=758796d8fdea3c095a6899865e50a7a80b99d12d63a6e0e881ac14dcb1da51c2
ARG CLOUDFLARED_SHA256_ARM64=4dcab96c353485a9b7f3919c2762f2875560553469460c821a696b6f16e2d947
# Runner untuk job Gitea dan GitLab (cmd/sky-guest/forge.go).
ARG GITEA_RUNNER_VERSION=6.2.1
ARG GITEA_RUNNER_SHA256_AMD64=86e379c4b012f747c764a1e675e53dde6f6b9cccd728d570296f30287b71064e
ARG GITEA_RUNNER_SHA256_ARM64=d3da600a01553fb0cd26b9ff78768e7bf0d25e546d91a2c00a26964bf0b4a757
ARG GITLAB_RUNNER_VERSION=19.6.3
ARG GITLAB_RUNNER_SHA256_AMD64=07307bfd43aa2b8999c0fce58214c2960a802238d80a7f222bdfc393d50c8e08
ARG GITLAB_RUNNER_SHA256_ARM64=4d94bbc72fb1987c7c376659cb8c28662d8c986a9ceabff4e2eb7178b6a0f75f
ARG TARGETARCH
ENV DEBIAN_FRONTEND=noninteractive
# Guest tidak butuh man/dokumentasi/terjemahan: jangan dipasang (rootfs jauh lebih kecil).
RUN printf '%s\n' 'path-exclude=/usr/share/doc/*' 'path-include=/usr/share/doc/*/copyright' \
      'path-exclude=/usr/share/man/*' 'path-exclude=/usr/share/info/*' 'path-exclude=/usr/share/lintian/*' \
      'path-exclude=/usr/share/locale/*' 'path-include=/usr/share/locale/locale.alias' \
      > /etc/dpkg/dpkg.cfg.d/01-slim
COPY image/packages.txt /tmp/packages.txt
# Paket Docker yang namanya berbeda per distro. locale-gen Debian membaca daftarnya dari /etc/locale.gen.
RUN . /etc/os-release \
 && case "$ID" in debian) docker=(docker-cli docker-compose) ;; *) docker=(docker-compose-v2) ;; esac \
 && apt-get update \
 && grep -v '^\s*#' /tmp/packages.txt | grep -v '^\s*$' | xargs apt-get install -y --no-install-recommends "${docker[@]}" \
 && echo 'en_US.UTF-8 UTF-8' >> /etc/locale.gen \
 && locale-gen en_US.UTF-8 \
 && apt-get clean && rm -rf /var/lib/apt/lists/* /var/cache/* /var/log/* /tmp/packages.txt
# User runner (uid 1001) dengan sudo tanpa password, seperti runner GitHub-hosted.
# Aman karena batas isolasi adalah VM sekali pakai, bukan user di dalam guest.
# Password '*': tidak bisa dipakai masuk, tetapi akunnya tidak dianggap terkunci oleh sshd.
RUN useradd -m -u 1001 -s /bin/bash -p '*' runner \
 && usermod -aG docker runner \
 && echo 'runner ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/runner \
 && chmod 0440 /etc/sudoers.d/runner
# Di luar home supaya tidak terlihat pengguna sandbox. Lokasinya sama dengan runnerDir di cmd/sky-guest.
WORKDIR /opt/actions-runner
RUN case "${TARGETARCH:-amd64}" in \
      amd64) arch=x64; sha=$RUNNER_SHA256_AMD64 ;; \
      arm64) arch=arm64; sha=$RUNNER_SHA256_ARM64 ;; \
      *) exit 1 ;; esac \
 && curl -fsSL -o runner.tgz \
      "https://github.com/actions/runner/releases/download/v${RUNNER_VERSION}/actions-runner-linux-${arch}-${RUNNER_VERSION}.tar.gz" \
 && echo "${sha}  runner.tgz" | sha256sum -c - \
 && tar -xzf runner.tgz && rm runner.tgz \
 && ./bin/installdependencies.sh \
 && rm -rf /var/lib/apt/lists/* \
 && chown -R runner:runner /opt/actions-runner
RUN case "${TARGETARCH:-amd64}" in \
      amd64) arch=amd64; sha=$CLOUDFLARED_SHA256_AMD64 ;; \
      arm64) arch=arm64; sha=$CLOUDFLARED_SHA256_ARM64 ;; \
      *) exit 1 ;; esac \
 && curl -fsSL -o /usr/local/bin/cloudflared \
      "https://github.com/cloudflare/cloudflared/releases/download/${CLOUDFLARED_VERSION}/cloudflared-linux-${arch}" \
 && echo "${sha}  /usr/local/bin/cloudflared" | sha256sum -c - \
 && chmod 0755 /usr/local/bin/cloudflared
RUN case "${TARGETARCH:-amd64}" in \
      amd64) arch=amd64; gitea=$GITEA_RUNNER_SHA256_AMD64; gitlab=$GITLAB_RUNNER_SHA256_AMD64 ;; \
      arm64) arch=arm64; gitea=$GITEA_RUNNER_SHA256_ARM64; gitlab=$GITLAB_RUNNER_SHA256_ARM64 ;; \
      *) exit 1 ;; esac \
 && curl -fsSL -o /usr/local/bin/gitea-runner \
      "https://gitea.com/gitea/runner/releases/download/v${GITEA_RUNNER_VERSION}/gitea-runner-${GITEA_RUNNER_VERSION}-linux-${arch}" \
 && curl -fsSL -o /usr/local/bin/gitlab-runner \
      "https://gitlab-runner-downloads.s3.amazonaws.com/v${GITLAB_RUNNER_VERSION}/binaries/gitlab-runner-linux-${arch}" \
 && printf '%s\n' "${gitea}  /usr/local/bin/gitea-runner" "${gitlab}  /usr/local/bin/gitlab-runner" | sha256sum -c - \
 && chmod 0755 /usr/local/bin/gitea-runner /usr/local/bin/gitlab-runner
COPY --from=guest-init /out/sky-guest-${TARGETARCH:-amd64} /sbin/sky-guest
COPY image/job-started.sh /opt/sky-runner/job-started.sh
COPY --from=kernel /kernel-version.txt /etc/sky-runner/kernel-version.txt
# Titik mount untuk init tahap 1; daftar software untuk pengguna dan audit.
# sky-guest menjalankan /usr/bin/dockerd; Debian menaruhnya di /usr/sbin.
RUN chmod 0755 /sbin/sky-guest /opt/sky-runner/job-started.sh \
 && { [ -x /usr/bin/dockerd ] || ln -s /usr/sbin/dockerd /usr/bin/dockerd; } \
 && mkdir -p /scratch /lower /newroot /var/lib/docker \
 && rm -f /etc/ssh/ssh_host_* \
 && rm -f /etc/machine-id && touch /etc/machine-id \
 && { echo "# sky-runner guest software list"; \
      echo "base: $(. /etc/os-release && echo "$PRETTY_NAME")"; \
      echo "kernel: $(cat /etc/sky-runner/kernel-version.txt)"; \
      echo "actions/runner: ${RUNNER_VERSION}"; \
      echo "gitea-runner: ${GITEA_RUNNER_VERSION}"; \
      echo "gitlab-runner: ${GITLAB_RUNNER_VERSION}"; \
      echo "cloudflared: ${CLOUDFLARED_VERSION}"; \
      echo "docker: $(dpkg-query -W -f '${Version}' docker.io)"; \
      echo; echo "## paket (dpkg)"; \
      dpkg-query -W -f '${Package} ${Version}\n'; } > /etc/sky-runner/software-list.txt

# --- rootfs.ext4 ------------------------------------------------------------
FROM --platform=$BUILDPLATFORM ${BUILD_IMAGE} AS mkfs
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN apt-get update && apt-get install -y --no-install-recommends e2fsprogs && rm -rf /var/lib/apt/lists/*

FROM mkfs AS ext4
COPY --from=rootfs / /rootfs
# mkfs.ext4 -d mengisi filesystem dari direktori tanpa mount (tanpa privileged).
# Rootfs dipasang read-only di VM, jadi tanpa journal.
RUN size_mb=$(du -sm /rootfs | cut -f1) \
 && mkfs.ext4 -q -F -L rootfs -O ^has_journal -E root_owner=0:0 -d /rootfs /rootfs.ext4 "$((size_mb + size_mb / 5 + 512))M"
# e2fsck exit 1 = sudah diperbaiki (wajar sebelum resize2fs -M); >= 2 = gagal.
RUN rc=0; e2fsck -fy /rootfs.ext4 >/dev/null || rc=$?; [ "$rc" -le 1 ]
RUN resize2fs -M /rootfs.ext4 >/dev/null && chmod 0444 /rootfs.ext4

# --- emulator ARM untuk host x86 ----------------------------------------------
# Rootfs kecil yang menjalankan image ARM lewat QEMU di dalam microVM x86 biasa
# (cmd/sky-guest/emulate.go). QEMU tidak pernah berjalan di host.
FROM --platform=linux/amd64 alpine:3.22 AS emulator
RUN apk add --no-cache qemu-system-aarch64 \
 && rm -rf /var/cache/apk /usr/share/qemu/edk2-* /usr/share/qemu/firmware \
 && mkdir -p /opt/arm64
COPY --from=guest-init /out/sky-guest-amd64 /sbin/sky-guest
COPY --from=kernel /vmlinux /opt/arm64/Image

FROM mkfs AS emulator-ext4
COPY --from=emulator / /rootfs
RUN size_mb=$(du -sm /rootfs | cut -f1) \
 && mkfs.ext4 -q -F -L emulator -O ^has_journal -E root_owner=0:0 -d /rootfs /emulator.ext4 "$((size_mb + size_mb / 5 + 32))M" \
 && chmod 0444 /emulator.ext4

# --- target akhir ------------------------------------------------------------
# Artefak saja, diekspor CI rilis:
#   docker buildx build -f image/Dockerfile --target artifacts --output type=local,dest=out .
FROM scratch AS artifacts-amd64
COPY --from=kernel /vmlinux /vmlinux
COPY --from=ext4 /rootfs.ext4 /rootfs.ext4
COPY --from=rootfs /etc/sky-runner/software-list.txt /software-list.txt

FROM artifacts-amd64 AS artifacts-arm64
COPY --from=emulator-ext4 /emulator.ext4 /emulator.ext4

FROM artifacts-${TARGETARCH:-amd64} AS artifacts
