# Running the server

This page is for admins.

## Connect GitHub

Without a GitHub App, sky-runner receives no jobs. Open [GitHub App](/dashboard#/settings/github) and follow the steps. The server address must be https and reachable from the internet.

## Who can use it

- **Invitations.** Invite people by email on the [Users](/dashboard#/users) page. The link is valid for 7 days.
- **Open sign-up.** When it's on, anyone with a GitHub account can sign up and run jobs on your machines. Usage limits still apply.

Admins sign in with email and password. Admin accounts can't sign in with GitHub.

## Labels, limits, and tenants

- [Labels](/dashboard#/labels) sets the names used in `runs-on` and their VM sizes.
- [Limits](/dashboard#/limits) apply to every tenant.
- [Tenants](/dashboard#/tenants) are the accounts or organizations that installed the GitHub App. Each tenant can get its own limits or be suspended.

Changes apply to the next job, without a restart.

## Sandboxes

[Sandboxes](/#/docs/sandbox) are off until you set a quota on the [Sandbox](/dashboard#/sandboxes) page. The quota caps all sandboxes combined and isn't reserved: runners use it whenever sandboxes don't. Hosts need agent and image v0.6.0 or newer.

On the same page, **Sizes and durations** sets the sandbox sizes and duration options. You can add, change, delete, or turn off sizes. Sandboxes that are already running don't change.

Two things are for admins only:

- Admins can still use sizes that are off.
- When creating a sandbox, admins can pick **No limit**. That sandbox runs until it's deleted and uses quota the whole time. Its contents are still lost if the agent or host restarts, and an agent upgrade on that host waits until the sandbox is deleted.

## Updating

The [Updates](/dashboard#/settings/updates) page tells you when a new version is out and how to install it. Back up the database before you update.

## Forgot the admin password

Run this on the control plane machine:

```bash
printf "%s\n" "New-Password-1!" | docker compose exec -T controller /sky-runner users set-password <email>
```
