---
key: recipe/pnpm-monorepo-corepack
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [pnpm, monorepo, corepack, node, vite, workspaces]
evidence: [matrix-pnpm-monorepo]
---
# pnpm workspace monorepo: corepack-pinned pnpm, `pnpm --filter <pkg> dev --host 0.0.0.0` without a stray `--`

Applies with pnpm-workspace.yaml / pnpm-lock.yaml. Pin pnpm to what the repo declares (package.json `packageManager` field) through corepack, and silence its download prompt:
```
IMAGE:
  ENVIRONMENT:
    VARIABLES:
      COREPACK_ENABLE_DOWNLOAD_PROMPT: "0"
  BUILD:
    - RUN: "apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*"
    - RUN: "corepack enable"
    - RUN: "corepack prepare pnpm@<version from packageManager> --activate"
WORKFLOWS:
  SCRIPTS:
    SETUP:
      - RUN: "pnpm install"
    RUN:
      - RUN: "pnpm --filter web dev --host 0.0.0.0 --port $PORT"
```
Which package to run: read the workspace packages for the one with a dev server (here `web`, Vite on 5173) and use `--filter <name>`.
Observed failure: `pnpm --filter web dev -- --host 0.0.0.0 --port $PORT` still bound 127.0.0.1 (the extra `--` was forwarded to the tool, so the flags were ignored). With pnpm, pass the flags directly after the script name.
Recent pnpm needs Node >= 22; match the base image to that.
Verify: smoke reports 5173 on 0.0.0.0.
