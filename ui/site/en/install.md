# Install the server

sky-runner has two parts. The control plane is the website, the queue, and the database. Hosts are the machines that run the VMs. They can share one machine or run on separate ones.

## What you need

- **For the control plane:** any Linux server with Docker and Compose. It doesn't need KVM. On Debian and Ubuntu, the installer adds Docker for you.
- **For a host:** an x86_64 or ARM64 machine with KVM. See [Adding machines](/#/docs/hosts).
- **A public domain with HTTPS**, through a reverse proxy you run yourself, such as Caddy, nginx, Traefik, or Dokploy. GitHub sends events to this address.

## 1. Start the control plane

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env
sudo ./scripts/install-controller.sh
```

In `.env`, set `SKY_PUBLIC_URL` to the address people will open, for example `https://runner.example.com`. The script fills in a random `POSTGRES_PASSWORD` if you leave it empty. It downloads ready-made images, so nothing is compiled on your server.

**Keep a copy of `.env` somewhere safe.** The database password also encrypts your GitHub App credentials, so don't change it later without setting `SKY_MASTER_KEY` to the old value.

## 2. Set up the reverse proxy

The control plane listens on `127.0.0.1:8080` over plain HTTP. Your proxy handles HTTPS. It needs a read timeout of at least 45 seconds, WebSocket support, and the `X-Forwarded-For` and `X-Forwarded-Proto` headers.

Caddy does all of this on its own, including the certificate:

```caddyfile
runner.example.com {
	request_body {
		max_size 1MB
	}
	reverse_proxy 127.0.0.1:8080
}
```

nginx:

```nginx
map $http_upgrade $sky_connection { default upgrade; '' ''; }
server {
    listen 443 ssl;
    http2 on;
    server_name runner.example.com;
    ssl_certificate     /etc/letsencrypt/live/runner.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/runner.example.com/privkey.pem;

    client_max_body_size 1m;
    location / {
        proxy_pass http://127.0.0.1:8080;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 60s;
        proxy_http_version 1.1;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $sky_connection;
    }
}
```

If the domain goes through the Cloudflare proxy, set its SSL/TLS mode to **Full (strict)**. Flexible mode causes a redirect loop.

## 3. Create the admin account

Open your address in a browser. The first visit asks you to create the super admin account.

**Do this right away.** Until an account exists, anyone who reaches the address can create it. If you can't do it yet, limit access in your proxy first.

## 4. Connect a GitHub App

One GitHub App serves every account that installs it. In the dashboard, open **Settings**, then **GitHub App**. The page shows each value to copy.

1. On GitHub, open **Settings → Developer settings → GitHub Apps → New GitHub App**.
2. Copy the homepage URL, callback URL, webhook URL, and webhook secret from the dashboard. Tick **Request user authorization (OAuth) during installation**.
3. Set the permissions below. Leave everything else at *No access*.
4. Under **Subscribe to events**, tick **Workflow job** only.
5. Choose **Any account** if other people will use your runners. Otherwise choose **Only on this account**.
6. Create the app, note its **App ID**, and generate a private key.
7. Back in the dashboard, enter the App ID, paste the contents of the `.pem` file, then press **Save and connect**. Delete the file afterwards.

| Permission | Access | Why |
|---|---|---|
| Repository: Actions | Read-only | Checks for forks, and shows steps and logs |
| Repository: Administration | Read and write | Registers runners on personal accounts |
| Repository: Metadata | Read-only | Required for every app |
| Organization: Self-hosted runners | Read and write | Registers runners on organizations |

To let users link their GitHub account, also create a **client secret** on GitHub and enter it with the client ID in the dashboard.

## 5. Add a host

Open **Hosts**, press **Add host**, and run the command it shows on your KVM machine. Then choose the images the host may run. [Adding machines](/#/docs/hosts) has the details.

## 6. Run a job

Install the GitHub App on your account or organization with the link in the dashboard, then set `runs-on: sky-runner-medium` in a workflow. [Getting started](/#/docs/start) has a complete example.

**Public repos in an organization:** GitHub's *Default* runner group doesn't serve public repos. If their jobs stay queued, allow public repos under **Organization settings → Actions → Runner groups**.

## Running a host inside a VM

The machine under it has to pass on its virtualization features, and jobs run slower than on a physical machine.

- **Proxmox:** set the VM's processor type to **host**, then stop and start the VM. Proxmox containers (CT) don't work.
- **VMware:** with the VM off, tick **Expose hardware assisted virtualization to the guest OS**.
- **Hyper-V:** with the VM off, run `Set-VMProcessor -VMName <name> -ExposeVirtualizationExtensions $true`.
- **Cloud:** a dedicated or bare-metal server is the safest choice. Most small VPS plans don't offer KVM.

### WSL2

WSL2 works for trying things out. Set `systemd=true` under `[boot]` in `/etc/wsl.conf`. On Windows 11, add this to `%UserProfile%\.wslconfig` so that WSL doesn't stop when you close the terminal:

```ini
[general]
instanceIdleTimeout=-1

[wsl2]
nestedVirtualization=true
vmIdleTimeout=-1
```

Run `wsl --shutdown`, open WSL again, then add the host.

## Invitations by email

Without a mail server, the dashboard shows an invitation link for you to send yourself. To send it by email, fill in the `SKY_SMTP_*` lines in `.env` and run `docker compose up -d`.

## Back up and update

Back up two things and keep them apart: the database and `.env`. Without `.env`, the GitHub App credentials in a backup can't be read.

```bash
docker compose exec -T postgres pg_dump -U skyrunner -Fc skyrunner > sky-runner.dump
```

To update, read the release notes, make a backup, and get the new version. Replace `X.Y.Z` with its number, and set `SKY_VERSION` in `.env` to the same number before you run the last line:

```bash
git fetch --tags && git checkout vX.Y.Z
sudo ./scripts/install-controller.sh
```

Then press **Upgrade agent** on each host that's marked as outdated.

## If something goes wrong

| What you see | What to do |
|---|---|
| The site doesn't open, or GitHub reports `502` | Run `curl http://127.0.0.1:8080/healthz` on the server. If that works, check your proxy. |
| GitHub reports `401` for a webhook | Copy the webhook secret from the dashboard to GitHub again. |
| GitHub reports `503` for a webhook | The GitHub App isn't connected yet. Finish step 4. |
| Sign-in is refused because of its origin | `SKY_PUBLIC_URL` must match the address in your browser. |
| A new host never comes online | Run `journalctl -u sky-agent -f` on that machine. |
| The host is online but takes no jobs | Choose an image on its page and wait for the download. |
| A job stays queued | Check the label, the limits, and the reason on the job page. |
