---
key: recipe/node-vite-bind
scope: PLATFORM
kind: RECIPE
nature: STATIC
audience: [naokifile]
tags: [node, vite, react, npm, binding]
evidence: [matrix-vite-react, matrix-pnpm-monorepo]
---
# Vite dev server: `--host 0.0.0.0 --port $PORT`, otherwise it listens on 127.0.0.1 only

Applies with vite in package.json (React/Vue/Svelte templates). Without --host Vite binds localhost; the smoke fails with "the app listens on 127.0.0.1:5173 only; bind it to 0.0.0.0 (for example --host 0.0.0.0)" (observed).

Working RUN (default Vite port 5173, declare it in IMAGE.PORTS):
```
npm run dev -- --host 0.0.0.0 --port ${PORT:-5173}
```
If the dev script already has flags, appending after `--` still works. For monorepos where the package manager runs the script directly (pnpm/yarn workspaces), see the pnpm note: a stray `--` changed the outcome there.
SETUP: `npm ci` (or the lockfile's manager). Use a node image matching the repo (node:22-bookworm-slim worked) and install curl (slim-images note).
Newer Vite also rejects unknown Host headers: see the host-protection catalog note (docs-based, not yet observed on a preview).
Verify: port 5173 listening on 0.0.0.0; GET / returns the HTML shell.
