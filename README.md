# sky-runner

**English** | [Bahasa Indonesia](README.id.md)

sky-runner is an open-source control plane for self-hosted GitHub Actions runners. Every job gets a new Firecracker microVM, and the VM is deleted when the job ends. It is for people and organizations who have a Linux machine with KVM and want their CI to start clean every time.

```yaml
jobs:
  build:
    runs-on: sky-runner-medium
```

There is no `config.sh`, no registration token to copy, and no runner that stays alive between jobs. Jobs on sky-runner don't use GitHub-hosted runner minutes.

> **Status: early stage, release [v0.13.1](https://github.com/UnknowUser0/sky-runner/releases/tag/v0.13.1).** The Go and UI jobs of [this project's own CI](https://github.com/UnknowUser0/sky-runner/actions/workflows/ci.yml) have run on sky-runner since 21 December 2026. The [formal end-to-end test](test/e2e/README.md), which includes isolation between VMs, **has not been recorded yet**, and the ARM64 images have never run on ARM hardware. See [limitations](docs/limitations.md).

sky-runner is free and has no paid tier. If it helps you, you can [sponsor the maintainer](https://github.com/sponsors/UnknowUser0).

The documents under `docs/` are written in Indonesian for now. The console and its built-in user guide are available in English.

## Who does what

- **The operator** runs the control plane, connects one GitHub App in the dashboard, and adds as many host machines as needed.
- **Users** install that GitHub App on their account or organization and write `runs-on`. They don't create an App or run a server.

## How it works

```mermaid
flowchart LR
  GH[GitHub] -- workflow_job webhook --> CD[your TLS<br/>reverse proxy]
  CD --> CT[controller]
  CT <--> PG[(PostgreSQL)]
  CT <-. cache .-> RD[(Redis)]
  CT -- JIT runner config --> GH
  AG[host agent<br/>systemd] -- claims jobs --> CD
  AG -- jailer --> VM1[microVM, job A]
  AG -- jailer --> VM2[microVM, job B]
  VM1 -- ephemeral runner --> GH
```

1. GitHub sends a `workflow_job` webhook. The controller verifies its HMAC signature and ignores duplicate deliveries.
2. The controller checks the label and the tenant's quota, then queues the request in Postgres.
3. Host agents ask for work. The controller tracks each host's capacity and prefers the least busy host. The agent starts a microVM through the Firecracker jailer.
4. The controller requests a just-in-time runner config from GitHub, and the agent passes it to the VM over vsock.
5. The runner takes one job. Then the VM is destroyed along with its disk, network, and cgroup.

More detail: [architecture](docs/architecture.md) and [security model](docs/security-model.md).

## Requirements

| | |
|---|---|
| Host machine | **Bare metal**, or a VM with **nested virtualization** and `/dev/kvm`. WSL2 works for trying it out ([guide](docs/install.md#66-wsl2)) |
| **Not supported** | System containers: LXC, LXD, Proxmox CT, OpenVZ, Docker. The preflight check rejects them |
| Host OS | Debian 12 (kernel 6.1, validated by Firecracker) or Ubuntu 24.04 LTS (kernel 6.8, best effort) |
| Architecture | x86_64 (runs x64 images, and ARM64 through slow emulation) or aarch64 (ARM64 images only) |
| Software | Control plane: an x86_64 machine with Docker Engine and Compose 2.23.1 or newer (the release image is `linux/amd64` only), or Dokploy. Host agent: systemd, nftables, iproute2, e2fsprogs, installed by the script. The agent doesn't need Docker |
| Network | A public domain with your own TLS reverse proxy (nginx, Caddy, Traefik, Dokploy) in front of the controller on port 8080 |
| Resources | At least 4 GiB RAM and 20 GiB disk. 16 GiB RAM and 100 GiB disk or more recommended |

Out of scope: macOS and Windows runners, GPUs, and CI systems other than GitHub Actions, Gitea Actions and GitLab CI. The VM image is much smaller than `ubuntu-latest`; see [limitations](docs/limitations.md).

## Quickstart

The controller, the agent, and the VM images are built by CI and downloaded from releases, so nothing is compiled on your servers.

**1. Start the control plane.** This machine doesn't need KVM.

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env        # set SKY_PUBLIC_URL=https://runner.example.com
sudo ./scripts/install-controller.sh     # installs Docker if needed, listens on 127.0.0.1:8080
```

The script is for Debian and Ubuntu. On another distro, or if you manage Docker yourself, use Compose directly. Only two files are needed:

```bash
mkdir -p ~/sky-runner && cd ~/sky-runner    # docker needs sudo unless you are in the docker group
curl -fsSLo docker-compose.yml https://raw.githubusercontent.com/UnknowUser0/sky-runner/v0.13.1/docker-compose.yml
curl -fsSLo .env https://raw.githubusercontent.com/UnknowUser0/sky-runner/v0.13.1/.env.example && chmod 600 .env
nano .env                                # set SKY_PUBLIC_URL, and POSTGRES_PASSWORD (e.g. openssl rand -hex 24)
docker compose config -q && docker compose pull && docker compose up -d --wait
curl -fsS http://127.0.0.1:8080/healthz  # ok
```

On Dokploy, deploy this repository as a Compose service, set `SKY_PUBLIC_URL` and `POSTGRES_PASSWORD` under Environment, and add your domain to the `controller` service on port 8080. Every `.env` variable is listed in the [installation guide](docs/install.md#5e-referensi-variabel-env).

**2. Point your TLS reverse proxy** at `127.0.0.1:8080`.

**3. Open `https://runner.example.com` right away** and create the super admin account. Until an account exists, anyone who reaches the address can create it.

**4. Connect GitHub, GitLab, or Gitea.** Go to **Settings → Applications**. Each tab shows the values to copy into that platform, then asks for the credentials it gives you.

**5. Add a host.** Go to **Machines → Hosts → Add host** and run the command it shows on your KVM machine:

```bash
curl -fsSL https://runner.example.com/install/agent.sh | sudo bash -s -- --controller https://runner.example.com --join srj_...
```

When the host is online, choose which images it may run. A host without an image takes no jobs.

**6. Install the GitHub App** on your account or organization using the link in the dashboard, and write `runs-on: sky-runner-medium`.

For more capacity, repeat step 5 on another machine. The [installation guide](docs/install.md) covers Compose without the script, every `.env` variable, proxies, Dokploy, nested virtualization, and troubleshooting.

## Labels

Labels, VM sizes, and the operating system (Ubuntu 26.04 or Debian 13) are managed in the console under **Machines → Labels**. A new installation starts with these:

| Label | vCPU | RAM | Disk |
|---|---|---|---|
| `sky-runner-small` | 2 | 4 GiB | 20 GiB |
| `sky-runner-medium` | 4 | 8 GiB | 40 GiB |
| `sky-runner-large` | 8 | 16 GiB | 80 GiB |

```yaml
name: ci
on: [push]
jobs:
  test:
    runs-on: sky-runner-medium
    timeout-minutes: 30
    steps:
      - uses: actions/checkout@v7
      - run: docker build -t app .   # Docker runs inside the VM, not on the host
      - run: docker run --rm app make test
```

## What's included

- **Web console** in English and Indonesian: queue, hosts, jobs, labels, quotas per tenant, users and invitations, notifications.
- **Sandboxes**, off by default: personal Linux VMs that sleep when idle, with a browser terminal, shared HTTP ports, and SSH through `sky-sbx`.
- **Several hosts and several disks per host**, placed by the controller without overcommit.
- **Prometheus metrics**, with an optional Grafana dashboard: `docker compose --profile monitoring up -d`.
- **Admin CLI** inside the controller container:

```bash
alias sky='docker compose exec controller /sky-runner'
sky status                     # queue, VMs, hosts, capacity
sky jobs --limit 20            # recent jobs with their VM and host
sky hosts drain <name>         # stop taking new jobs, let running VMs finish
sky tenants                    # quotas and usage
sky doctor                     # check the config, database, hosts, and GitHub App
```

Day-to-day work such as backups, upgrades, and rollbacks is in the [operations guide](docs/operations.md).

## Security in short

- One job, one new microVM. The isolation boundary is the hypervisor, not a container.
- No service mounts `docker.sock`. Docker in a workflow uses the VM's own daemon.
- Firewall rules block a VM from reaching the host, other VMs, private networks, and cloud metadata (`169.254.169.254`). The public internet is open.
- Only the controller holds the GitHub App credentials. They are stored encrypted in the database.
- Jobs from fork pull requests in public repositories are rejected by default.

Known gaps are listed in the [security model](docs/security-model.md) and [limitations](docs/limitations.md). Please report vulnerabilities through [SECURITY.md](SECURITY.md), not a public issue.

## Development

```bash
go test ./...                     # unit tests and static checks
cd ui && bun install && bun test  # console
# integration tests with a real, empty Postgres database:
SKY_TEST_DATABASE_URL='postgres://user:pass@127.0.0.1:5432/skytest?sslmode=disable' go test -p 1 ./...
shellcheck scripts/*.sh
```

Changes reach `main` only through a pull request with a green `ci-ok` check. CI for outside contributors starts after a maintainer approves it. See [CONTRIBUTING.md](CONTRIBUTING.md) and [how to translate the console](docs/translating.md).

## FAQ

**Why not LXC or Proxmox CT?** Firecracker needs `/dev/kvm`. A system container shares the kernel with its host, so isolation would depend on the container again, which is what sky-runner is meant to avoid.

**Does it work on a cloud VM?** Yes, if the provider supports nested virtualization and `/dev/kvm` appears in the VM. Boot and disk access are slower. See the [notes per platform](docs/install.md#6-nested-virtualization).

**Why is the host agent not in Docker Compose?** It needs root, host cgroups, network namespaces, and nftables. In a container it would be privileged anyway and harder to audit. See [ADR-0003](docs/adr/0003-agent-systemd-not-container.md).

**Is a job that exceeds its quota cancelled on GitHub?** No. sky-runner doesn't provide a runner for it, so it stays queued until GitHub cancels it. The reason is shown on the job page.

## Documentation

In Indonesian unless noted:

- [Installation](docs/install.md), [operations](docs/operations.md), and [limitations](docs/limitations.md)
- [Architecture](docs/architecture.md), [security model](docs/security-model.md), and [decision records](docs/adr)
- [End-to-end test procedure](test/e2e/README.md)
- [Translating the console](docs/translating.md) (also in English)

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
