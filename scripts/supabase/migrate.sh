#!/usr/bin/env bash
# Replace the stage and prod placeholders with the corresponding Supabase project refs before use.
# Applies supabase/migrations to stage or prod by hand, with the operator's own
# `supabase login` (no CI token), and marks the commit so "Build and push" may
# deploy it: the ECS deploy waits for the status supabase/migrations=success.
#
#   scripts/supabase/migrate.sh stage [sha]     # sha defaults to origin/stage
#   scripts/supabase/migrate.sh prod  [sha]     # sha defaults to origin/main
#
# It shows the dry run and asks before applying. A failed push marks the
# commit as failure, which aborts the waiting deploy.
set -euo pipefail

env="${1:-}"
case "$env" in
  stage) ref="ref98f34510858de8453"; branch="stage" ;;
  prod)  ref="ref4a3c520aa6ade6423"; branch="main" ;;
  *) echo "usage: $0 stage|prod [sha]" >&2; exit 2 ;;
esac
repo="rosvelthq/naoki-agents"
root="$(git rev-parse --show-toplevel)"

git -C "$root" fetch -q origin "$branch"
sha="$(git -C "$root" rev-parse "${2:-origin/$branch}")"
echo "env=$env project=$ref commit=$sha"

# Apply exactly that commit's migrations, from a clean tree of it.
tree="$(mktemp -d)"
cleanup() { git -C "$root" worktree remove --force "$tree" >/dev/null 2>&1 || true; }
trap cleanup EXIT
git -C "$root" worktree add -q --detach "$tree" "$sha"

supabase --workdir "$tree" link --project-ref "$ref" >/dev/null
echo "--- dry run"
supabase --workdir "$tree" db push --linked --include-all --dry-run

read -r -p "Apply these migrations to $env? [y/N] " answer
if [ "$answer" != "y" ] && [ "$answer" != "Y" ]; then
  echo "not applied; commit not marked"
  exit 1
fi

mark() {
  gh api "repos/$repo/statuses/$sha" -f state="$1" -f context=supabase/migrations \
    -f description="$2" >/dev/null
  echo "marked $sha: supabase/migrations=$1"
}

if supabase --workdir "$tree" db push --linked --include-all --yes; then
  mark success "applied by $(git config user.name) with migrate.sh"
else
  mark failure "db push failed (see the operator's terminal)"
  exit 1
fi
