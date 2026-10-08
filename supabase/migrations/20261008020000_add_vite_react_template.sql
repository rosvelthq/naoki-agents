-- Vite + React: the fastest web starter in the template catalog.
-- Same row as the workbench seed (scripts/service/seed .../templates.go,
-- viteReact); inserted once, never overwritten.

INSERT INTO vcs_templates
    (package_id, version, name, description, stacks, naokifile, installation, published_at, created_at, updated_at)
SELECT $tpl$vite-react$tpl$, 1, $tpl$Vite + React$tpl$, $tpl$React 19 and TypeScript on Vite. The fastest web starter: the dev server is up in under a second, with hot reload in the preview.$tpl$, $tpl${"language": {"typescript": "5"}, "framework": {"react": "19", "vite": "6"}}$tpl$::jsonb, $tpl$COMPILER: "1.0"
TAG: vite-react-v1
IMAGE:
  NAME: naoki/vite-react
  BASE: node:22-alpine
  WORKDIR: /workspace/repo
  PORTS:
    - "${nki.service.web.port}:5173"
  CMD: ["sh"]
  ENVIRONMENT:
    VARIABLES:
      NODE_ENV: development
      NPM_CONFIG_FUND: "false"
      NPM_CONFIG_AUDIT: "false"
      NPM_CONFIG_UPDATE_NOTIFIER: "false"
  BUILD:
    - RUN: apk add --no-cache git
  VERIFY:
    - RUN: node --version
    - RUN: npm --version
    - RUN: git --version
WORKFLOWS:
  ENVIRONMENT:
    CPU: "1"
    MEMORY: "512Mi"
    TIMEOUT: "30m"
  SCRIPTS:
    SETUP:
      - RUN: npm ci --prefer-offline || npm install
    RUN:
      - RUN: npm run dev
    CHECK:
      - RUN: npm run lint
    BUILD:
      - RUN: npm run build$tpl$, $tpl$[{"run": "npx --yes create-vite@6 vite-scaffold --template react-ts && cp -a vite-scaffold/. . && rm -rf vite-scaffold && npm pkg set name=web && printf '%s\\n' \"import { defineConfig } from 'vite'\" \"import react from '@vitejs/plugin-react'\" \"\" \"// The dev server is reached through the Naoki preview proxy.\" \"export default defineConfig({\" \"  plugins: [react()],\" \"  server: { host: true, port: 5173, strictPort: true, allowedHosts: true },\" \"})\" > vite.config.ts && npm install --no-audit --no-fund", "timeout_seconds": 300}]$tpl$::jsonb, now(), now(), now()
WHERE NOT EXISTS (
    SELECT 1 FROM vcs_templates WHERE package_id = $tpl$vite-react$tpl$ AND version = 1
);
