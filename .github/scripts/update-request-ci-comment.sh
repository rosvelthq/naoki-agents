#!/usr/bin/env bash
# Rewrite the /request-ci status comment from live workflow_dispatch run state.
# Env: GH_TOKEN, COMMENT_ID, HEAD_SHA, HEAD_REF
# Optional: REPO (defaults to GITHUB_REPOSITORY)
set -euo pipefail

repo="${REPO:-${GITHUB_REPOSITORY:?}}"
comment_id="${COMMENT_ID:?}"
head_sha="${HEAD_SHA:?}"
head_ref="${HEAD_REF:?}"
short_sha="$(printf '%s\n' "$head_sha" | cut -c1-7)"

status_cell() {
  local conclusion="${1:-}" status="${2:-}" url="${3:-}"
  if [ "$status" = "completed" ]; then
    case "$conclusion" in
      success) printf '✅ [success](%s)' "$url" ;;
      failure) printf '❌ [failure](%s)' "$url" ;;
      cancelled) printf '⚪ [cancelled](%s)' "$url" ;;
      skipped) printf '⏭️ [skipped](%s)' "$url" ;;
      *) printf '❓ [%s](%s)' "${conclusion:-unknown}" "$url" ;;
    esac
  elif [ -z "$url" ] || [ "$url" = "null" ]; then
    printf '⏳ queued'
  else
    printf '🔄 [running](%s)' "$url"
  fi
}

find_run() {
  local workflow="$1"
  gh run list --repo "$repo" --workflow="$workflow" --branch="$head_ref" \
    --event=workflow_dispatch --limit 10 \
    --json databaseId,status,conclusion,url,headSha \
    | jq -c --arg sha "$head_sha" '[.[] | select(.headSha == $sha)] | .[0] // empty'
}

cell_from_json() {
  local json="${1:-}"
  if [ -z "$json" ] || [ "$json" = "null" ]; then
    printf '⏳ queued'
    return
  fi
  status_cell \
    "$(printf '%s\n' "$json" | jq -r '.conclusion // empty')" \
    "$(printf '%s\n' "$json" | jq -r '.status // empty')" \
    "$(printf '%s\n' "$json" | jq -r '.url // empty')"
}

unit_json="$(find_run check-service-test-unit.yml || true)"
lint_json="$(find_run check-service-linter.yml || true)"
e2e_json="$(find_run check-service-test-e2e.yml || true)"

unit_cell="$(cell_from_json "$unit_json")"
lint_cell="$(cell_from_json "$lint_json")"
e2e_cell="$(cell_from_json "$e2e_json")"

unit_status="$(printf '%s\n' "${unit_json:-}" | jq -r '.status // empty')"
lint_status="$(printf '%s\n' "${lint_json:-}" | jq -r '.status // empty')"
e2e_status="$(printf '%s\n' "${e2e_json:-}" | jq -r '.status // empty')"

title="🔄 **CI running**"
if [ "$unit_status" = "completed" ] && [ "$lint_status" = "completed" ] && [ "$e2e_status" = "completed" ]; then
  unit_c="$(printf '%s\n' "$unit_json" | jq -r .conclusion)"
  lint_c="$(printf '%s\n' "$lint_json" | jq -r .conclusion)"
  e2e_c="$(printf '%s\n' "$e2e_json" | jq -r .conclusion)"
  if [ "$unit_c" = "success" ] && [ "$lint_c" = "success" ] && [ "$e2e_c" = "success" ]; then
    title="✅ **CI passed**"
  else
    title="❌ **CI failed**"
  fi
fi

body="$(
  printf '%s on `%s` (`%s`)\n\n' "$title" "$head_ref" "$short_sha"
  printf '| Check | Status |\n'
  printf '|-------|--------|\n'
  printf '| unit | %s |\n' "$unit_cell"
  printf '| lint | %s |\n' "$lint_cell"
  printf '| e2e | %s |\n\n' "$e2e_cell"
  printf 'Later pushes need another `/request-ci`.\n'
)"

# One retry: concurrent check finishes can race on the same comment.
if ! gh api "repos/${repo}/issues/comments/${comment_id}" -X PATCH -f body="$body" >/dev/null; then
  sleep 2
  gh api "repos/${repo}/issues/comments/${comment_id}" -X PATCH -f body="$body" >/dev/null
fi
echo "Updated comment $comment_id → $title"
