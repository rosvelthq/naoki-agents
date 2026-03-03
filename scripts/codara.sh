#!/usr/bin/env bash
# Run setup (build + env), then run codara from the directory where the user called it.

set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
ORIGINAL_PWD="${PWD}"

source "${SCRIPT_DIR}/setup.sh"
cd "${ORIGINAL_PWD}"
/tmp/codara "$@"
