---
key: recipe/node-next-dev-bind
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [node, next, nextjs, npm, binding]
evidence: [matrix-next-plain, matrix-next-naokifile]
---
# Next.js dev server: `next dev -H 0.0.0.0 -p $PORT` on node slim with curl

Applies with next in package.json. `next dev` binds localhost (loopback only) unless told otherwise.

Working (node:22-bookworm-slim, PORTS ["3000"]):
```
BUILD:
  - RUN: "apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*"
SETUP:
  - RUN: "npm ci"            # package-lock.json present; use `npm install` if there is no lockfile
RUN:
  - RUN: "npm run dev -- --hostname 0.0.0.0 --port ${PORT:-3000}"     # -H / -p are the short forms
```
The `--` passes the flags through npm to `next dev`. Pick the package manager from the lockfile (pnpm-lock.yaml -> pnpm, yarn.lock -> yarn, see the pnpm note); take the Node major from `engines`/.nvmrc.
The dev server compiles pages on first request, so the first preview load is slow; that is not a failure.
Next 15+ may log warnings about cross-origin dev requests when the page is opened from another hostname; see the host-protection catalog note (not observed to break here).
Verify: smoke sees 3000 listening on 0.0.0.0 and GET / returns 200.
