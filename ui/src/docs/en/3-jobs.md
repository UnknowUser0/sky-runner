# Jobs and logs

## What happens to a job

1. GitHub tells sky-runner about a new job.
2. sky-runner checks the label, the repo, and the quota. Jobs that don't qualify are rejected.
3. The machine with the most free room creates a VM. If all machines are full, the job waits.
4. The runner runs the job.
5. The VM is deleted with everything in it.

## Reading logs

Open a job on the [Jobs](/dashboard#/jobs) page, then press **View log**. GitHub only opens the log once the job finishes. While the job runs, you see its steps and their status.

Logs of a private repo can only be opened by the account owner and by organization members who have access to that repo on GitHub. sky-runner admins get no exception. Logs of public repos can be opened by anyone who is signed in.

## If a job is rejected

The reason is shown on the job page. A rejected job still looks *Queued* on GitHub until you cancel it, or until GitHub cancels it after 24 hours.

| Reason | What you can do |
|---|---|
| Unknown label | Check the spelling of `runs-on` against the [Labels](/dashboard#/labels) page. |
| Label is turned off | Use another label from the [Labels](/dashboard#/labels) page, or ask the admin to turn it back on. |
| Repo isn't turned on | Turn on the repo on the [Repos](/dashboard#/repos) page. |
| VM size over the limit | Use a smaller label, or ask the admin to raise the limit. |
| Daily quota reached | Wait until the next day. Quota days are counted in UTC. |
| Job from a fork rejected | An admin has to allow jobs from forks for your account. |

Once the cause is fixed, re-run the job from GitHub.

## If a job waits a long time

Open the [Capacity](/#/capacity) page. If no vCPUs are free, the job runs after another VM finishes. Jobs also wait when your account has reached its limit of VMs at once.
