# Labels and what's in a VM

A label sets the size of the VM and its CPU type. The list for this server is on the [Labels](/dashboard#/labels) page, because admins can add, change, or turn off labels.

Default labels after a new install:

| Label | vCPUs | RAM | Disk |
|---|---|---|---|
| `sky-runner-small` | 2 | 4 GiB | 20 GiB |
| `sky-runner-medium` | 4 | 8 GiB | 40 GiB |
| `sky-runner-large` | 8 | 16 GiB | 80 GiB |

Use one sky-runner label per job. You can add GitHub's architecture label, `x64` or `arm64`, as long as it matches the label's image.

## What's available in the VM

- Ubuntu 26.04, or Debian 13 if the label uses a Debian image, with git, git-lfs, Python 3, and Docker including Buildx and Compose.
- `sudo` without a password.
- Outbound internet access over IPv4.

The full list is in `/etc/sky-runner/software-list.txt` inside the VM.

## What differs from ubuntu-latest

- **Language toolchains aren't installed.** Use actions such as `actions/setup-node` or `actions/setup-go`.
- **There's no systemd.** `systemctl` doesn't work.
- **IPv6 is off.**
- **Nothing is cached on the machine between jobs.** Use `actions/cache`.

## ARM64 labels

On an ARM machine, this image runs directly on the CPU. On an x86 machine, the ARM CPU is emulated, so it's much slower. Emulation suits compatibility tests and light builds, not large compiles.
