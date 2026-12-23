# Adding machines

This page is for admins. A machine that runs VMs is called a host.

## Requirements

- An x86_64 or ARM64 CPU with KVM enabled: a physical machine, or a VM with nested virtualization.
- Debian 12 is recommended. Ubuntu 24.04 works too.
- Not a system container such as LXC, Proxmox CT, or OpenVZ.
- WSL2 works for trying things out, but the host goes down when Windows sleeps.

Check for KVM on the machine:

```bash
ls -l /dev/kvm
```

## Install

1. Open [Hosts](/dashboard#/hosts), then press **Add host** and give it a name.
2. Copy the command and run it on that machine. The command works only once.
3. Once the host is online, choose the images it may run. Without an image, the host takes no jobs.

## Capacity

A host keeps 2 vCPUs, 2 GiB of RAM, and 20 GiB of disk for its own system. VMs use the rest, without overcommit: a new VM is created only if there's really enough vCPU, RAM, and disk.

## Maintenance

- **Drain** stops new jobs and lets running VMs finish. Use it before you restart the machine.
- **Upgrade agent** appears when the agent on a host is outdated. The host is drained, gets the new version, then takes jobs again.
- **Revoke host** disconnects the machine for good. VMs still running there are marked as failed.

Useful commands on the machine:

```bash
sudo sky-agent status
sudo sky-agent logs -f
```
