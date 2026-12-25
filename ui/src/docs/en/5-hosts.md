# Adding machines

This page is for admins. A machine that runs VMs is called a host.

## Requirements

- An x86_64 or ARM64 CPU with KVM enabled: a physical machine, or a VM with nested virtualization.
- Debian 12 is recommended. Ubuntu 24.04 works too. Other systems, such as Debian 13, get a warning from the check and aren't guaranteed.
- Not a system container such as LXC, Proxmox CT, or OpenVZ.
- WSL2 works for trying things out, but the host goes down when Windows sleeps.

Check for KVM on the machine:

```bash
ls -l /dev/kvm
```

## Install

1. Open [Hosts](/dashboard#/hosts), then press **Add host** and give it a name.
2. Copy the command and run it on that machine. The command works only once.
3. Once the host is online, choose the images it may run. Without an image, the host takes no jobs. Debian images need agent v0.9.0.

## Capacity

A host keeps 1 vCPU, 1 GiB of RAM, and 5 GiB on each disk for its own system. VMs use the rest, without overcommit: a new VM is created only if there's really enough vCPU, RAM, and disk.

## Machine usage

The host page charts CPU, RAM, disk space, disk reads and writes, and network over 1 hour, 24 hours, or 7 days. The numbers cover the whole machine, including VMs and other programs. The host needs agent v0.12.0 or newer. A gap in a line means the host didn't report at that time.

## More than one disk

On the host page, under **Disks**, tick the disks VMs may use. At first that's only the main disk. The host needs agent v0.7.0 or newer.

- Each VM lives entirely on one disk, the one with the most room. Free space isn't pooled: an 80 GiB VM needs a single disk with 80 GiB free.
- One copy of each image serves every disk, and it stays on the main disk. Use your fastest disk as the main disk, because every VM reads its system from there. Agents older than v0.10.0 still copy images to each disk, about 2.4 GB per image.
- A disk you untick takes no new VMs. VMs already on it run until they finish.
- Disks must be ext4, XFS, or btrfs, and at least 10 GiB.

Mounted disks show up on their own. For a disk that is still empty, run this on the machine. It asks for confirmation, formats the disk, and mounts it. Disks that already hold data are refused.

```bash
sudo sky-agent disk list
sudo sky-agent disk add /dev/sdb
```

On WSL, a new disk often shows up only after `sudo sky-agent restart`. Restarting stops running VMs.

## Maintenance

- **Drain** stops new jobs and lets running VMs finish. Use it before you restart the machine.
- **Upgrade agent** appears when the agent on a host is outdated. The host is drained, gets the new version, then takes jobs again.
- **Revoke host** disconnects the machine for good. VMs still running there are marked as failed.

Useful commands on the machine:

```bash
sudo sky-agent status
sudo sky-agent logs -f
```
