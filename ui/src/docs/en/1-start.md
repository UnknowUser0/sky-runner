# Getting started

sky-runner runs GitHub Actions, GitLab CI, and Gitea Actions jobs on your own machines. Every job gets a fresh VM, and that VM is deleted as soon as the job finishes.

## Set up your account

1. Open the [dashboard](/dashboard), then sign in with GitHub, GitLab, or Gitea, or through an invitation from an admin. The buttons you see depend on the platforms your admin turned on.
2. Choose the repos that can use the runners. On GitHub, first install the GitHub App with the button on the home page. On GitLab and Gitea, select **Turn on** next to a repo on the [Repos](/dashboard#/repos) page; the webhook is installed for you.

One account can be linked to all three platforms on the [Account](/dashboard#/account) page, and you can then sign in with any of them.

GitLab repos appear only if you are a Maintainer or Owner. Gitea repos appear only if you are an admin there.

## Write your first workflow

On GitHub and Gitea, set `runs-on` to one of the sky-runner labels:

```yaml
name: test
on: push

jobs:
  test:
    runs-on: sky-runner-medium
    steps:
      - uses: actions/checkout@v4
      - run: echo "Hello from sky-runner"
```

On GitLab, write the label in `tags`:

```yaml
test:
  tags: [sky-runner-medium]
  script: echo "Hello from sky-runner"
```

After you push, the job shows up on the [Jobs](/dashboard#/jobs) page a few seconds later.

## Pages anyone can open

- [Active runners](/) shows the runners that are live right now. For private repos, only the owner's name is visible.
- [Capacity](/#/capacity) shows the total CPU, RAM, and disk of all machines.
