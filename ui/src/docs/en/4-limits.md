# Limits and security

## Usage limits

Limits are counted per GitHub account or organization. The defaults are:

| Limit | Default | When reached |
|---|---|---|
| VMs at once | 4 | The next jobs wait |
| Jobs per day | 200 | Jobs are rejected |
| VM minutes per day | 600 | Jobs are rejected |
| Length of one job | 360 minutes | The VM is stopped |

Admins can change these for everyone or for a single account. Your usage today is on the dashboard home page. Days are counted in UTC.

## Isolation

- Every job runs in its own VM with its own kernel, not in a shared container.
- VMs can't reach the host machine, other VMs, or private networks.
- The VM and its disk are deleted after one job, so nothing carries over to the next.

## Jobs from forks

Jobs from forks are rejected by default. A pull request from a fork contains someone else's code, and that code would run with internet access from your machine. Admins can allow it per tenant.

## What sky-runner stores

sky-runner stores the names of repos, workflows, and jobs, with their status and times. It doesn't store the contents of your repos. Logs are fetched from GitHub when you open them.
