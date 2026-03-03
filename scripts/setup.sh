#!/usr/bin/env bash

set -e
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
CODARA_ROOT="${SCRIPT_DIR}/.."
ORIGINAL_PWD="${PWD}"

cd "${CODARA_ROOT}"
go build -o /tmp/codara ./presentation/cli
# Source .env so exports apply to current shell (no execute permission needed)
. "${CODARA_ROOT}/.env"
cd "${ORIGINAL_PWD}"

export CODARA_ROOT
