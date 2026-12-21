#!/bin/sh
# Hook ACTIONS_RUNNER_HOOK_JOB_STARTED: lapis kedua kebijakan fork (security-model §7).
# Lapis pertama ada di controller, tetapi runner JIT bisa mengambil job mana pun
# yang labelnya cocok, termasuk job dari fork yang sudah ditolak controller.
# Exit non-zero dari hook ini menggagalkan job sebelum langkah pertama
# (perlu dicek ulang terhadap perilaku runner versi yang dipin).
set -eu

[ "${SKY_ALLOW_FORK:-0}" = "1" ] && exit 0

case "${GITHUB_EVENT_NAME:-}" in
  pull_request|pull_request_target|pull_request_review|pull_request_review_comment) ;;
  *) exit 0 ;;
esac

if [ -z "${GITHUB_EVENT_PATH:-}" ] || [ ! -r "$GITHUB_EVENT_PATH" ]; then
  echo "sky-runner: event payload tidak terbaca, job PR ditolak demi keamanan" >&2
  exit 1
fi

head=$(jq -r '.pull_request.head.repo.full_name // empty' "$GITHUB_EVENT_PATH")
base=$(jq -r '.repository.full_name // empty' "$GITHUB_EVENT_PATH")

if [ -z "$head" ] || [ "$head" != "$base" ]; then
  echo "sky-runner: job dari fork (${head:-tidak diketahui}) ditolak. Admin dapat mengizinkan lewat allow_fork_jobs tenant." >&2
  exit 1
fi
exit 0
