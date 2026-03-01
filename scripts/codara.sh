#!/usr/bin/env bash
# Build from repo root (so go.work and module replace directives work),
# then run the temporary binary from the directory where the user called codara.

set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
REPO_ROOT="${SCRIPT_DIR}/.."
ORIGINAL_PWD="${PWD}"

cd "${REPO_ROOT}"
go build -o /tmp/codara ./presentation
cd "${ORIGINAL_PWD}"
exec /tmp/codara "$@"
