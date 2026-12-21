# Base image sky-runner: kernel + rootfs guest microVM.
#
# Dibangun pipeline rilis (.github/workflows/ci.yml, job base-image) menjadi aset GitHub Release;
# host agent mengunduhnya sendiri. Tidak ada service Compose untuk ini.
# Build manual (mis. base image kustom, lihat docs/install.md):
#   docker buildx build -f image/Dockerfile --target artifacts --output type=local,dest=out .
#
# Semua langkah berjalan di dalam `docker build` (BuildKit). Tidak ada container
# yang me-mount Docker socket. Build pertama memakan waktu (kompilasi kernel);
# berikutnya memakai cache layer.

ARG UBUNTU_IMAGE=ubuntu:noble-20261214

# --- init guest (Go statis) -------------------------------------------------
FROM golang:1.27.5-bookworm AS guest-init
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/sky-guest ./cmd/sky-guest
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/sky-guest ./cmd/sky-guest

# --- kernel guest -----------------------------------------------------------
FROM ${UBUNTU_IMAGE} AS kernel
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
# LTS 6.1: guest kernel yang divalidasi Firecracker (docs/kernel-policy.md).
# Perbarui ke rilis 6.1.y terbaru secara berkala (perlu dicek ulang tiap rilis).
ARG KERNEL_VERSION=6.1.196
ARG FC_VERSION=v1.18.0
RUN apt-get update \
 && apt-get install -y --no-install-recommends build-essential bc bison flex libelf-dev libssl-dev \
      curl ca-certificates xz-utils python3 \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /build
# Satu RUN: unduh, verifikasi, kompilasi, simpan vmlinux, buang seluruh source tree.
# Layer hasilnya hanya berisi vmlinux (kecil, murah di-cache). Config dasar dari repo
# Firecracker pada tag yang sama dengan binary host.
# ponytail: checksum diambil dari sha256sums.asc kernel.org lewat TLS tanpa verifikasi
# tanda tangan GPG -> tambahkan `gpg --verify` dengan kunci Greg KH bila dibutuhkan.
COPY image/kernel/sky-runner.config /tmp/sky-runner.config
RUN set -e \
 && curl -fsSLO "https://cdn.kernel.org/pub/linux/kernel/v6.x/linux-${KERNEL_VERSION}.tar.xz" \
 && curl -fsSL -o sha256sums.asc "https://cdn.kernel.org/pub/linux/kernel/v6.x/sha256sums.asc" \
 && grep " linux-${KERNEL_VERSION}.tar.xz\$" sha256sums.asc | sha256sum -c - \
 && tar -xf "linux-${KERNEL_VERSION}.tar.xz" \
 && curl -fsSL -o base.config \
      "https://raw.githubusercontent.com/firecracker-microvm/firecracker/${FC_VERSION}/resources/guest_configs/microvm-kernel-ci-x86_64-6.1.config" \
 && cd "linux-${KERNEL_VERSION}" \
 && cp ../base.config .config \
 && scripts/kconfig/merge_config.sh -m .config /tmp/sky-runner.config \
 && make olddefconfig \
 && make -j"$(nproc)" vmlinux \
 && strip --strip-debug vmlinux \
 && cp vmlinux /vmlinux \
 && echo "linux ${KERNEL_VERSION} (firecracker ${FC_VERSION} guest config + image/kernel/sky-runner.config)" > /kernel-version.txt \
 && cd / && rm -rf /build /tmp/sky-runner.config

# --- rootfs guest -----------------------------------------------------------
FROM ${UBUNTU_IMAGE} AS rootfs
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
ARG UBUNTU_IMAGE
ARG RUNNER_VERSION=2.339.1
ARG RUNNER_SHA256=54f810059f43463d2caf9d57fec2fc04fab8f57fd207c6d77be57ff7f07ba11f
ENV DEBIAN_FRONTEND=noninteractive
# Guest tidak butuh man/dokumentasi/terjemahan: jangan dipasang (rootfs jauh lebih kecil).
RUN printf '%s\n' 'path-exclude=/usr/share/doc/*' 'path-include=/usr/share/doc/*/copyright' \
      'path-exclude=/usr/share/man/*' 'path-exclude=/usr/share/info/*' 'path-exclude=/usr/share/lintian/*' \
      'path-exclude=/usr/share/locale/*' 'path-include=/usr/share/locale/locale.alias' \
      > /etc/dpkg/dpkg.cfg.d/01-slim
COPY image/packages.txt /tmp/packages.txt
RUN apt-get update \
 && grep -v '^\s*#' /tmp/packages.txt | grep -v '^\s*$' | xargs apt-get install -y --no-install-recommends \
 && locale-gen en_US.UTF-8 \
 && apt-get clean && rm -rf /var/lib/apt/lists/* /var/cache/* /var/log/* /tmp/packages.txt
# User runner (uid 1001) dengan sudo tanpa password, seperti runner GitHub-hosted.
# Aman karena batas isolasi adalah VM sekali pakai, bukan user di dalam guest.
RUN useradd -m -u 1001 -s /bin/bash runner \
 && usermod -aG docker runner \
 && echo 'runner ALL=(ALL) NOPASSWD:ALL' > /etc/sudoers.d/runner \
 && chmod 0440 /etc/sudoers.d/runner
WORKDIR /home/runner/actions-runner
RUN curl -fsSL -o runner.tgz \
      "https://github.com/actions/runner/releases/download/v${RUNNER_VERSION}/actions-runner-linux-x64-${RUNNER_VERSION}.tar.gz" \
 && echo "${RUNNER_SHA256}  runner.tgz" | sha256sum -c - \
 && tar -xzf runner.tgz && rm runner.tgz \
 && ./bin/installdependencies.sh \
 && rm -rf /var/lib/apt/lists/* \
 && chown -R runner:runner /home/runner
COPY --from=guest-init /out/sky-guest /sbin/sky-guest
COPY image/job-started.sh /opt/sky-runner/job-started.sh
COPY --from=kernel /kernel-version.txt /etc/sky-runner/kernel-version.txt
# Titik mount untuk init tahap 1; daftar software untuk pengguna dan audit.
RUN chmod 0755 /sbin/sky-guest /opt/sky-runner/job-started.sh \
 && mkdir -p /scratch /lower /newroot /var/lib/docker \
 && rm -f /etc/machine-id && touch /etc/machine-id \
 && { echo "# sky-runner guest software list"; \
      echo "base: ${UBUNTU_IMAGE:-ubuntu}"; \
      echo "kernel: $(cat /etc/sky-runner/kernel-version.txt)"; \
      echo "actions/runner: ${RUNNER_VERSION}"; \
      echo "docker: $(dpkg-query -W -f '${Version}' docker.io)"; \
      echo; echo "## paket (dpkg)"; \
      dpkg-query -W -f '${Package} ${Version}\n'; } > /etc/sky-runner/software-list.txt

# --- rootfs.ext4 ------------------------------------------------------------
FROM ${UBUNTU_IMAGE} AS ext4
SHELL ["/bin/bash", "-o", "pipefail", "-c"]
RUN apt-get update && apt-get install -y --no-install-recommends e2fsprogs && rm -rf /var/lib/apt/lists/*
COPY --from=rootfs / /rootfs
# mkfs.ext4 -d mengisi filesystem dari direktori tanpa mount (tanpa privileged).
# Rootfs dipasang read-only di VM, jadi tanpa journal.
RUN size_mb=$(du -sm /rootfs | cut -f1) \
 && mkfs.ext4 -q -F -L rootfs -O ^has_journal -E root_owner=0:0 -d /rootfs /rootfs.ext4 "$((size_mb + size_mb / 5 + 512))M"
# e2fsck exit 1 = sudah diperbaiki (wajar sebelum resize2fs -M); >= 2 = gagal.
RUN rc=0; e2fsck -fy /rootfs.ext4 >/dev/null || rc=$?; [ "$rc" -le 1 ]
RUN resize2fs -M /rootfs.ext4 >/dev/null && chmod 0444 /rootfs.ext4

# --- target akhir ------------------------------------------------------------
# Artefak saja, diekspor CI rilis:
#   docker buildx build -f image/Dockerfile --target artifacts --output type=local,dest=out .
FROM scratch AS artifacts
COPY --from=kernel /vmlinux /vmlinux
COPY --from=ext4 /rootfs.ext4 /rootfs.ext4
COPY --from=rootfs /etc/sky-runner/software-list.txt /software-list.txt
