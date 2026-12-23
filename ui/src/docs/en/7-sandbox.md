# Sandboxes

A sandbox is a disposable Linux VM with a terminal in your browser. Any account can create one on the [Sandbox](/dashboard#/sandboxes) page, as long as the admin has set a quota and there is room.

| Size | vCPU | RAM | Disk |
|---|---|---|---|
| Small | 1 | 2 GiB | 10 GiB |
| Medium | 2 | 4 GiB | 20 GiB |
| Large | 4 | 8 GiB | 40 GiB |

Those are the defaults. An admin can add, change, or delete sizes, so go by the **Create sandbox** form.

It has the same contents as a job VM: Ubuntu, Docker, Git, and `sudo` without a password. `systemctl` doesn't work.

**Everything in a sandbox is deleted for good when its time runs out.** You can extend it, up to the limit the admin set (24 hours after creation by default). Keep your work outside the sandbox, for example with `git push`.

## Terminal

The shell keeps running when you close the tab or lose your connection. Several tabs show the same shell. Press F6 to leave the terminal with the keyboard.

## Sharing an HTTP port

Start a server in the sandbox, then enter its port number under HTTP ports. You get an `https://….trycloudflare.com` address that anyone who knows it can open. Setting it up can take up to a minute. If it is refused because of too many new addresses, wait a few minutes.

- HTTP and WebSocket only. For other protocols, use `sky-sandbox-cli forward`.
- The address is random and changes every time you share the port again.
- Traffic goes through a free Cloudflare service with no uptime guarantee. Don't use it for production.

## From your own computer

`sky-sandbox-cli` opens SSH to a sandbox and forwards ports straight to your computer, with no public address. Your computer needs OpenSSH, which Windows 10 and 11, macOS, and most Linux systems already have. The tool's messages are in Indonesian.

Linux and macOS:

```bash
os=$(uname -s | tr A-Z a-z); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
curl -fLo sky-sandbox-cli "https://github.com/UnknowUser0/sky-runner/releases/latest/download/sky-sandbox-cli-$os-$arch"
chmod +x sky-sandbox-cli && sudo mv sky-sandbox-cli /usr/local/bin/
```

Windows (PowerShell):

```powershell
$d = "$env:LOCALAPPDATA\Microsoft\WindowsApps"
Invoke-WebRequest https://github.com/UnknowUser0/sky-runner/releases/latest/download/sky-sandbox-cli-windows-amd64.exe -OutFile "$d\sky-sandbox-cli.exe"
```

Then sign in once. Your browser opens and asks you to approve:

```bash
sky-sandbox-cli login https://your-console-address
```

| Command | What it does |
|---|---|
| `sky-sandbox-cli list` | Lists your sandboxes |
| `sky-sandbox-cli ssh coba-1` | Opens a shell |
| `sky-sandbox-cli ssh coba-1 docker ps` | Runs a single command |
| `sky-sandbox-cli forward coba-1 3000 8080:80` | Port 3000 to 3000, and 80 in the sandbox to 8080 on your computer |

A device stays signed in for 30 days. You can revoke it on the [Account](/dashboard#/account) page.
