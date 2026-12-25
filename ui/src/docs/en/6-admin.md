# Running the server

This page is for admins.

## Connect GitHub, GitLab, and Gitea

All three are set up on one page: [Applications](/dashboard#/settings/apps). Connect at least one, because no jobs come in without it. The server address must be https and reachable from the internet.

- **[GitHub](/dashboard#/settings/apps/github).** Create one GitHub App and follow the four steps.
- **[GitLab](/dashboard#/settings/apps/gitlab).** Create an application in GitLab with the Redirect URI shown, **Confidential** checked, and the `api` scope. Then fill in its Application ID and Secret.
- **[Gitea](/dashboard#/settings/apps/gitea).** Create an OAuth2 application in Gitea with the Redirect URI shown and **Confidential Client** checked. Then fill in its Client ID and Client Secret.

Users can then link their account and choose their own repos, and the webhook is installed for them. The sign-in button for each platform appears once [sign-up is open](/dashboard#/users).

Sign-in works with one GitLab server and one Gitea server. Gitea before 1.23 gives the application full access to the user's account; newer versions limit it.

### Access token connections

Optional. Use one for a second server, or for a single organization or group you manage yourself without user sign-in.

1. Create an access token. On Gitea it needs repository (read and write), organization (read), and user (read), and its owner must be an admin of the repositories. On GitLab it needs the `api` scope, and its owner must be Maintainer or Owner of the projects.
2. Fill in the server address, the owner, and the token on that platform's tab, then select **Add a connection**.
3. Add the webhook on Gitea or GitLab with the address and secret shown. Select only **Workflow Job** on Gitea, or **Job events** on GitLab.

Only admins can see tenants from these connections.

### Before you start

If sky-runner has a private IP address, Gitea blocks the webhook until you add that address to `ALLOWED_HOST_LIST` in the `[webhook]` section of `app.ini`.

Both this server and the VMs must be able to reach the Gitea or GitLab address. Update the base image on your hosts to image-v0.9.0 or newer first.

On Gitea, write the label in `runs-on`:

```yaml
jobs:
  build:
    runs-on: sky-runner-small
```

On GitLab, write it in `tags`:

```yaml
build:
  tags: [sky-runner-small]
  script: make
```

Each linked account and each connection is a [tenant](/dashboard#/tenants) with the same limits as the others. Job logs open on Gitea or GitLab.

## Who can use it

- **Invitations.** Invite people by email on the [Users](/dashboard#/users) page. The link is valid for 7 days.
- **Open sign-up.** When it's on, anyone with an account on a connected platform (GitHub, GitLab, or Gitea) can sign up and run jobs on your machines. Usage limits still apply.

Admins who have a password sign in with their email and that password, not with GitHub, GitLab, or Gitea. Admins without a password sign in with their platform account.

## Admins and the super admin

The first account, created during setup, is the **super admin**. Other admins can't demote, turn off, or delete it, and the server refuses those requests even when they're sent straight to the API.

On the [Users](/dashboard#/users) page, admins can:

- **Make admin** for a user who has signed in at least once, including with GitHub, GitLab, or Gitea. If the account has no password, whoever controls its platform account also controls the console, so make sure that account uses 2FA.
- **Make user** for any admin except the super admin. That person's admin sessions end right away.

At least one active admin must always remain. Nobody can change their own account.

To move the super admin role to another admin, run this on the control plane machine:

```bash
docker compose exec -T controller /sky-runner users set-super <email>
```

## Labels, limits, and tenants

- [Labels](/dashboard#/labels) sets the names used in `runs-on` or `tags` and their VM sizes. A label that's off isn't served for regular users, but tenants linked to an admin account can still use it.
- [Limits](/dashboard#/limits) apply to every tenant.
- [Tenants](/dashboard#/tenants) are the accounts or organizations that installed the GitHub App, plus GitLab and Gitea accounts and connections. Each tenant can get its own limits or be suspended.

Changes apply to the next job, without a restart.

## Sandboxes

[Sandboxes](/#/docs/sandbox) are off until you set a quota on the [Sandbox](/dashboard#/sandboxes) page. The quota caps all sandboxes combined and isn't reserved: runners use it whenever sandboxes don't. Hosts need agent v0.8.0 and image v0.8.0 or newer.

Users pick Ubuntu or Debian when they create a sandbox. To make Debian available, tick a Debian image on a host page.

On the same page, you can add, change, delete, or turn off each size and each **time before sleep**. Existing sandboxes don't change.

A sleeping sandbox gives back its vCPUs and RAM, but its disk still counts. It's deleted after 7 days without being opened; change that number in **Set quota**.

Two things are for admins only:

- Admins can still use sizes and durations that are off.
- When creating a sandbox, admins can pick **Never sleeps**. That sandbox uses quota until it's deleted, and starts again on its own after the agent or host restarts.

An agent upgrade puts every sandbox on that host to sleep once its jobs finish. Their contents stay.

A sandbox's disk lives on one host only, unless R2 or S3 storage is set in the server's `.env`. With that set, the disk is backed up every time the sandbox sleeps, and another host can continue it if its host goes down. Deleting a sandbox also deletes its backup, usually within a minute.

Create one private bucket and one API key limited to that bucket, fill in `SKY_S3_ENDPOINT`, `SKY_S3_BUCKET`, `SKY_S3_ACCESS_KEY`, and `SKY_S3_SECRET_KEY`, then run `docker compose up -d`. Hosts need agent v0.11.0. The Sandbox page shows when the last backup was made, and why if one failed.

## Updating

The [Updates](/dashboard#/settings/updates) page tells you when a new version is out and how to install it. Back up the database before you update.

## Forgot the admin password

Run this on the control plane machine:

```bash
printf "%s\n" "New-Password-1!" | docker compose exec -T controller /sky-runner users set-password <email>
```
