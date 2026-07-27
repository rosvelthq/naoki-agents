#!/usr/bin/env bash
# Create or finalize a per-job /request-ci status comment.
#
# Env:
#   MODE            create | finalize
#   WORKFLOW_TITLE  exact GitHub workflow name, e.g. [Check] service test unit
#   PR_NUMBER       pull request number
#   HEAD_SHA        full commit SHA
#   RUN_URL         actions run URL
#   GH_TOKEN        required
#   REPO            optional (default GITHUB_REPOSITORY)
#   COMMENT_ID      required for finalize
#   JOB_STATUS      required for finalize: success | failure | cancelled
#
# create → prints comment id on stdout
set -euo pipefail

repo="${REPO:-${GITHUB_REPOSITORY:?}}"
mode="${MODE:?}"
title="${WORKFLOW_TITLE:?}"
pr_number="${PR_NUMBER:?}"
head_sha="${HEAD_SHA:?}"
run_url="${RUN_URL:?}"
short_sha="$(printf '%s\n' "$head_sha" | cut -c1-7)"

status_line() {
  local status="$1"
  case "$status" in
    success) printf '✅ **%s** — success (`%s`)' "$title" "$short_sha" ;;
    failure) printf '❌ **%s** — failure (`%s`)' "$title" "$short_sha" ;;
    cancelled) printf '⚪ **%s** — cancelled (`%s`)' "$title" "$short_sha" ;;
    running) printf '🔄 **%s** — running (`%s`)' "$title" "$short_sha" ;;
    *) printf '❓ **%s** — %s (`%s`)' "$title" "$status" "$short_sha" ;;
  esac
}

render_body() {
  local status="$1"
  printf '%s\n\n' "$(status_line "$status")"
  printf '[View run](%s)\n' "$run_url"
}

patch_comment() {
  local comment_id="$1" body="$2"
  if ! gh api "repos/${repo}/issues/comments/${comment_id}" -X PATCH -f body="$body" >/dev/null; then
    sleep 2
    gh api "repos/${repo}/issues/comments/${comment_id}" -X PATCH -f body="$body" >/dev/null
  fi
}

case "$mode" in
  create)
    body="$(render_body running)"
    comment_id="$(
      gh api "repos/${repo}/issues/${pr_number}/comments" \
        -f body="$body" \
        --jq .id
    )"
    printf '%s\n' "$comment_id"
    ;;
  finalize)
    comment_id="${COMMENT_ID:?}"
    job_status="${JOB_STATUS:?}"
    body="$(render_body "$job_status")"
    patch_comment "$comment_id" "$body"
    echo "Updated comment ${comment_id} → ${job_status}" >&2
    ;;
  *)
    echo "unknown MODE=${mode}" >&2
    exit 1
    ;;
esac
