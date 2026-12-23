# Getting started

sky-runner runs GitHub Actions jobs on your own machines. Every job gets a fresh VM, and that VM is deleted as soon as the job finishes.

## Set up your account

1. Open the [dashboard](/dashboard), then sign in with GitHub or through an invitation from an admin.
2. Install the GitHub App on your account or organization. The button is on the dashboard home page.
3. Choose the repos that can use the runners. You can change this at any time on the [Repos](/dashboard#/repos) page.

## Write your first workflow

Set `runs-on` to one of the sky-runner labels:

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

After you push, the job shows up on the [Jobs](/dashboard#/jobs) page a few seconds later.

## Pages anyone can open

- [Active runners](/) shows the runners that are live right now. For private repos, only the owner's name is visible.
- [Capacity](/#/capacity) shows the total CPU, RAM, and disk of all machines.
