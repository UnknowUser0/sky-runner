# Security model

sky-runner runs other people's code on your machines. This page explains what it assumes, what protects you, and which risks remain.

## What it assumes

Anyone who can start a workflow is treated as an attacker with full control inside their VM: root access, Docker, and the VM's network. That could be a malicious teammate, a stolen account, a compromised dependency, or a pull request from a fork.

It doesn't protect against a malicious host administrator or a compromised GitHub.

## Isolation

- **One job, one new VM.** VMs aren't reused. The base image is read-only, and each VM's changes go to a disk that's deleted with it.
- **Two layers around each VM.** Firecracker runs with few virtual devices, inside a jail with its own user ID, file system, and network.
- **CPU, memory, and process limits** apply to each VM, along with a maximum running time.
- **Docker runs inside the VM.** No service gets access to Docker on the host.

## Network

VMs can reach the public internet over IPv4. They can't reach:

- the host
- other VMs
- private networks, unless the operator allows one
- the cloud metadata address, `169.254.169.254`

## Secrets

- The GitHub App's private key and webhook secret stay on the control plane, encrypted in the database. Hosts never receive them.
- A VM receives only a runner configuration that works for one job. It's sent once, over a private channel, and never saved to the database.
- Session tokens, host tokens, and join tokens are saved only as hashes.

## Pull requests from forks

They're rejected by default. A second check inside the VM stops a fork's job if it reaches a runner anyway. For public repos, also turn on **Require approval for all external contributors** in GitHub's Actions settings.

## Risks that remain

- **Undiscovered bugs in KVM, Firecracker, or the host's kernel** can break the isolation. Install updates quickly.
- **Jobs can send data out.** They need the internet to download packages, so they can also misuse it from your IP address.
- **Network bandwidth of jobs and disk speed of all VMs aren't limited yet.** One busy VM can slow down others.
- **Deleted data can stay on the physical disk** until it's overwritten. Only root on the host can read it. Encrypt the host's disk.
- **The first visitor becomes super admin.** Create the account right after you install the server.
- **The control plane is the most sensitive part.** Whoever controls it also has root access to every host, because agents get their upgrades from it.
- **The GitHub App needs broad access on personal accounts:** *Administration: write*. Installing it on an organization needs less.
- **CPU side channels** are only partly covered. If tenants don't trust each other, turn off SMT on the hosts.

## Checking a release

Releases are built by GitHub Actions and come with a signed record of their origin:

```bash
gh attestation verify sky-agent --repo UnknowUser0/sky-runner
```

## Reporting a vulnerability

Please don't open a public issue. Use [GitHub's private report form](https://github.com/UnknowUser0/sky-runner/security/advisories/new), and include the version, the steps, and the impact. We aim to reply within 3 working days, but this is a volunteer project, so it can take longer. Only the latest release gets security fixes.
