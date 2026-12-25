# Install the server

sky-runner has two parts. The control plane is the website, the queue, and the database. Hosts are the machines that run the VMs. They can share one machine or run on separate ones.

## What you need

- **For the control plane:** an x86_64 Linux server with Docker Engine and Compose 2.23.1 or newer, or a Dokploy server. It doesn't need KVM. The released image is for x86_64 only. On Debian and Ubuntu, the install script adds Docker for you.
- **For a host:** an x86_64 or ARM64 machine with KVM. See [Adding machines](/#/docs/hosts).
- **A public domain with HTTPS**, through a reverse proxy you run yourself, such as Caddy, nginx, Traefik, or Dokploy. GitHub sends events to this address.

## 1. Start the control plane

The control plane is a controller, a Postgres database, and a Redis cache, run by Docker Compose. Pick one of the three ways below. They give the same result, and all of them download ready-made images, so nothing is compiled on your server.

### With the install script (Debian and Ubuntu)

```bash
git clone https://github.com/UnknowUser0/sky-runner.git && cd sky-runner
cp .env.example .env && nano .env
sudo ./scripts/install-controller.sh
```

In `.env`, set `SKY_PUBLIC_URL` to the address people will open, for example `https://runner.example.com`. The script installs Docker if it's missing, fills in a random `POSTGRES_PASSWORD` if you leave it empty, and starts everything.

### With Docker Compose

Use this on other distributions, or when you manage Docker yourself. You only need two files from the release:

```bash
sudo mkdir -p /opt/sky-runner && cd /opt/sky-runner
V=0.14.1
sudo curl -fsSLo docker-compose.yml "https://raw.githubusercontent.com/UnknowUser0/sky-runner/v$V/docker-compose.yml"
sudo curl -fsSLo .env "https://raw.githubusercontent.com/UnknowUser0/sky-runner/v$V/.env.example"
sudo chmod 600 .env
sudo sed -i "s|^SKY_PUBLIC_URL=.*|SKY_PUBLIC_URL=https://runner.example.com|" .env
sudo sed -i "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" .env
sudo docker compose config -q
sudo docker compose pull
sudo docker compose up -d --wait
curl -fsS http://127.0.0.1:8080/healthz
```

`docker compose config -q` prints nothing when `.env` is complete. The last line prints `ok` once the controller is running. Run later `docker compose` commands from the same folder.

### On Dokploy

1. Create a **Compose** service from the Git repository `https://github.com/UnknowUser0/sky-runner.git`, with the Compose path `./docker-compose.yml`.
2. Under **Environment**, set `SKY_PUBLIC_URL` and `POSTGRES_PASSWORD`.
3. Under **Domains**, add your domain to the `controller` service on port `8080` with HTTPS.
4. Press **Deploy**. Dokploy handles the certificate, so you can skip step 2 below.

We haven't tried this on a real Dokploy server yet.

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

## Settings in .env

Only `SKY_PUBLIC_URL` and `POSTGRES_PASSWORD` are required. After you change `.env`, run `docker compose up -d` (on Dokploy, press **Deploy**).

| Setting | Default | What it does |
|---|---|---|
| `SKY_PUBLIC_URL` | (required) | The https address people open, with no path |
| `POSTGRES_PASSWORD` | (required) | The database password. It also encrypts the GitHub App credentials unless `SKY_MASTER_KEY` is set |
| `SKY_VERSION` | the latest release | Which release of the control plane to run |
| `SKY_HTTP_BIND`, `SKY_HTTP_PORT` | `127.0.0.1`, `8080` | Where the controller listens on the server |
| `SKY_MASTER_KEY` | the database password | Set it to the old password if you ever change `POSTGRES_PASSWORD` |
| `SKY_REDIS_URL` | the bundled Redis | Another Redis server, or empty to run without one |
| `SKY_TRUSTED_PROXIES` | local and private networks | Which proxies may tell the controller a visitor's IP address |
| `SKY_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `SKY_SMTP_*` | off | Sends invitations by email |
| `SKY_S3_*` | off | Backs up sandboxes to Cloudflare R2, AWS S3, or MinIO |
| `GRAFANA_ADMIN_*` | `admin` | Grafana sign-in, only with `docker compose --profile monitoring up -d` |

`SKY_MASTER_KEY`, `SKY_TRUSTED_PROXIES`, and `SKY_LOG_LEVEL` take effect with the `docker-compose.yml` of v0.11.0 and later.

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

If you installed with Docker Compose, download that release's `docker-compose.yml` again as in step 1, keep your `.env`, then run:

```bash
sudo docker compose pull && sudo docker compose up -d --wait --remove-orphans
```

On Dokploy, change `SKY_VERSION` under **Environment** and press **Deploy**.

Then press **Upgrade agent** on each host that's marked as outdated.

## If something goes wrong

| What you see | What to do |
|---|---|
| `docker compose` says `required variable ... is missing a value` | Fill in that setting in `.env`, and run the command from the folder that has `.env`. |
| `docker compose pull` says `no matching manifest` | The released image runs on x86_64 only. Use an x86_64 server. |
| The site doesn't open, or GitHub reports `502` | Run `curl http://127.0.0.1:8080/healthz` on the server. If that works, check your proxy. |
| GitHub reports `401` for a webhook | Copy the webhook secret from the dashboard to GitHub again. |
| GitHub reports `503` for a webhook | The GitHub App isn't connected yet. Finish step 4. |
| Sign-in is refused because of its origin | `SKY_PUBLIC_URL` must match the address in your browser. |
| A new host never comes online | Run `journalctl -u sky-agent -f` on that machine. |
| The host is online but takes no jobs | Choose an image on its page and wait for the download. |
| A job stays queued | Check the label, the limits, and the reason on the job page. |
