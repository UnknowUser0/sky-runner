# Limitations

What sky-runner doesn't do, how it differs from GitHub's own runners, and what hasn't been tested yet. This matches v0.14.1.

## Not supported

- **macOS and Windows runners.** Firecracker only runs Linux guests.
- **CI systems other than GitHub Actions, Gitea Actions, and GitLab CI**, such as Forgejo and Jenkins.
- **GPU jobs** and PCI passthrough.
- **Hosts inside a system container**, such as LXC, Proxmox CT, OpenVZ, or Docker.
- **WSL2 for production.** The host stops when Windows sleeps or restarts.
- **A shared cache between jobs on the host.** It could leak data from one tenant to another. Use `actions/cache`.

## Compared with ubuntu-latest

| | ubuntu-latest | sky-runner |
|---|---|---|
| Preinstalled tools | Hundreds | A small set |
| Languages such as Node, Go, and Java | Installed | Use `actions/setup-*` |
| Docker and service containers | Yes | Yes, inside the VM |
| `sudo` | No password | No password |
| systemd | Yes | No, `systemctl` doesn't work |
| IPv6 | Yes | Off |

## Gitea and GitLab

- **GitLab hasn't been tested against a real server yet.** Gitea has been tested with version 1.26.2, but not yet inside a VM.
- **Hosts need image-v0.9.0.** Older base images can't run these jobs.
- **User sign-in hasn't been tested against real GitLab and Gitea servers yet.** Sign-in covers one GitLab server and one Gitea server; others connect with an access token and a webhook you add by hand.
- **The application needs broad access.** GitLab only offers the `api` scope for this, and Gitea before 1.23 gives full access to the account.
- **Job logs open on Gitea or GitLab**, not in the dashboard.
- **A rejected fork job on Gitea can run for a few seconds** if a VM with the same label picks it up. The server then stops that VM.

## GitHub behavior to know about

- **A VM isn't tied to one job.** A VM created for job A can pick up job B if both have the same label and belong to the same tenant.
- **Rejected jobs aren't cancelled on GitHub.** They stay queued until you cancel them, or until GitHub does after 24 hours.
- **Logs open after a job ends.** GitHub doesn't provide them earlier.

## Sharing one installation

- **All tenants share the hosts.** The VM is what separates them. A host reserved for one tenant isn't available yet.
- **There's no two-factor sign-in.**
- **There's no billing.** Limits per tenant are set by the admin.
- **Jobs have no priority.** A tenant with many jobs can delay others, up to its limit of VMs at once.

## Sandboxes

- **Without R2 or S3 storage, the disk lives on one host only.** If that host breaks, the contents are gone. With it, the disk is backed up when the sandbox sleeps, so changes made since then can still be lost.
- **Sleeping turns the VM off.** Running programs stop, because memory isn't saved.
- **Shared HTTP ports have no uptime guarantee.** They go through a free Cloudflare service, and the address is random.

## Running it

- **Restarting an agent stops every VM on that host.** Running jobs fail, and sandboxes go to sleep.
- **There's one control plane.** Running several copies isn't supported.
- **A VM can't span two disks.** An 80 GiB label needs one disk with 80 GiB free.
- **Every VM reads its system from the main disk.** If that disk is slow or broken, all VMs on the host are affected.

## Not tested yet

- **ARM64 on real ARM hardware.** The images are released but have never run on an ARM machine.
- **The formal end-to-end test**, including isolation between two tenants at the same time. What has been shown is daily use: this project's own CI runs on sky-runner.
- **One base image for several disks**, new in v0.10.0, hasn't run with real VMs yet.
- **More than one host.** Placement was only tested with simulated agents.
- The Dokploy setup, Prometheus and Grafana, and the sample proxy settings.
