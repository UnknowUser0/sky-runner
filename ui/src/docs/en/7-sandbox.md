# Sandboxes

A sandbox is a personal Linux VM with a terminal in your browser. Any account can create one on the [Sandbox](/dashboard#/sandboxes) page, as long as the admin has set a quota and there is room.

| Size | vCPU | RAM | Disk |
|---|---|---|---|
| Small | 1 | 2 GiB | 10 GiB |
| Medium | 2 | 4 GiB | 20 GiB |
| Large | 4 | 8 GiB | 40 GiB |

Those are the defaults. An admin can add, change, or delete sizes, so go by the **Create sandbox** form.

Pick Ubuntu 26.04 or Debian 13 when you create it. You can't change the OS later. It has the same contents as a job VM: Docker, Git, and `sudo` without a password. `systemctl` doesn't work.

## Sleeping and waking

A sandbox goes to sleep on its own once no terminal or SSH session has been connected for the time you picked when creating it. Programs running inside don't count, so keep the terminal open while something still has to finish.

- **Pause** puts it to sleep right away. A paused sandbox doesn't wake on its own, even one that never sleeps. An admin can pause anyone's sandbox; its owner can still wake it.
- **While asleep, its VM is off.** Files, packages, and Docker images and containers stay. Running programs stop, and `/tmp` is cleared.
- **Opening it again wakes it up**, from the sandbox page or over SSH. That usually takes a few seconds. If its host is full, it waits for room.
- Shared ports go down while it sleeps. Share them again after it wakes; the address changes.
- Docker containers start again on their own only if you created them with `--restart always`.

**A sandbox that sleeps for 7 days without being opened is deleted for good**, with a notification a day earlier. The admin can change that number.

## Backups

If the admin turned them on, a sandbox is backed up every time it goes to sleep, and its page shows when that last happened. Use **Pause** to back it up right away.

If its host goes down:

- **Nothing changed since the last backup:** just open the sandbox. It continues on another host, usually within a few minutes.
- **Something changed after it:** wait for the host to come back, or choose **Restore backup**. Changes made after that backup are lost.
- **Never backed up:** wait for the host to come back.

Still keep important work elsewhere, for example with `git push`.

## Terminal

The shell keeps running when you close the tab or lose your connection. Several tabs show the same shell. Press F6 to leave the terminal with the keyboard.

## Sharing an HTTP port

Start a server in the sandbox, then enter its port number under HTTP ports. You get an `https://….trycloudflare.com` address that anyone who knows it can open. Setting it up can take up to a minute. If it is refused because of too many new addresses, wait a few minutes.

- HTTP and WebSocket only. For other protocols, use `sky-sbx forward`.
- The address is random and changes every time you share the port again.
- Traffic goes through a free Cloudflare service with no uptime guarantee. Don't use it for production.

## From your own computer

`sky-sbx` opens SSH to a sandbox and forwards ports straight to your computer, with no public address. Your computer needs OpenSSH, which Windows 10 and 11, macOS, and most Linux systems already have.

Linux and macOS:

```bash
curl -fsSL https://runner.skyxserver.com/sky-sbx.sh | sh
```

Windows (PowerShell):

```powershell
irm https://runner.skyxserver.com/sky-sbx.ps1 | iex
```

On Debian and Ubuntu, the script adds an apt repository, so later updates come with `sudo apt update && sudo apt upgrade`. On macOS you can also use Homebrew: `brew install UnknowUser0/tap/sky-sbx`.

Then sign in once. Your browser opens and asks you to approve:

```bash
sky-sbx login
```

This connects to `runner.skyxserver.com`. If your console is somewhere else, use `sky-sbx login --server https://your-console-address`.

## Direct SSH

Once you're signed in, plain `ssh` knows your sandboxes, and so do `scp`, `rsync`, and VS Code Remote SSH. You'll find the ID in `sky-sbx list` and on the sandbox page:

```bash
ssh sbx_ID@sky-sbx
scp file.txt sbx_ID@sky-sbx:
```

`login` adds one `Include` line to `~/.ssh/config`. Your other settings aren't changed.

| Command | What it does |
|---|---|
| `sky-sbx list` | Lists your sandboxes |
| `sky-sbx ssh coba-1` | Opens a shell |
| `sky-sbx ssh coba-1 docker ps` | Runs a single command |
| `sky-sbx forward coba-1 3000 8080:80` | Port 3000 to 3000, and 80 in the sandbox to 8080 on your computer |

A device stays signed in for 30 days. You can revoke it on the [Account](/dashboard#/account) page.
