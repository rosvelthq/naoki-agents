# Presentation service workbench

Developer UI for the Go HTTP API under `source/service/presentation/service`.

## Quick start

```bash
# From repo root — API must be running (scripts/service/start)
go run -C scripts/service/workbench .
```

Open http://localhost:5173. The Vite dev server proxies `/api` → `VITE_PROXY_TARGET` (default `http://127.0.0.1:8080`).

Prefer the Go launcher over bare `npm run dev`: it merges presentation `.env` and local Supabase status into `VITE_SUPABASE_*` and mirrors `INTERNAL__AUTH__*` into `VITE_AUTH_*` for the Password tab.

## Layout

| Area | Route | Purpose |
|------|-------|---------|
| Overview | `/` | Getting started, auth tiers, links to docs |
| Guided app | `/app/*` | Forms for orgs, projects, tickets, templates — start at `/app/account` for session |
| HTTP playground | `/playground` | Raw requests with route presets |
| API reference | `/api` | Searchable catalog → open preset in playground |
| GitHub OAuth | `/integrations/github/*` | OAuth and install callback flows |

## Auth model (matches API middleware)

| Scope | Headers |
|-------|---------|
| Public | — |
| Bearer | `Authorization: Bearer <token>` |
| Org | Bearer + `X-Organization-Id: <uuid>` |

Manage session and org from the workspace bar (top). Playground fields override per request.

## Source of truth

| Artifact | Path |
|----------|------|
| Route presets | `src/data/routePresets.ts` ← keep aligned with `routes.go` |
| OpenAPI | `source/service/adapters/httpapi/platform/docs/openapi.yaml` |
| API client | `src/lib/api.ts` |
| Global state | `src/store/workbenchStore.ts` (persisted in localStorage) |

## Component map

**Layout (guided app default):** `.wb-stack` vertical rhythm, `GuidedSection` / `GuidedPageIntro` / `GuidedBreadcrumb` — avoid stacking card boxes.

```
src/components/workbench/
  GuidedSection, GuidedPageIntro, GuidedBreadcrumb   Airy page sections (preferred over cards)
  SessionGate, Callout                               Auth/org gates and inline alerts
  FormField, WbInput, WbTextarea, WbSelect   Label + shadcn inputs (workbench API)
  WbButton                                     Product button variants → shadcn Button
  RefreshButton                                List refresh control
  AsyncFeedback                                Gate / error / empty for async lists
  DataTable                                    Table shell (shadcn Table + mint border)
  SearchSelectField, StatusBadge               Combobox + status pills (Badge)
  KeyValueGrid                                 Detail label/value rows
  PageHeader                                   Top-level route titles (Overview, /api, /playground)
  RoutePresetRow, ScopeFilterBar, ApiScopeBadge API reference UX
src/lib/useWorkbenchSession.ts   Bearer/org context for guided pages
src/lib/useAsyncList.ts            Fetch + loading/error for list pages
src/components/playground/         Playground panels
src/components/ui/                 shadcn/Radix primitives (do not import from pages)
src/app/                           Guided app pages
src/pages/                         Top-level routes
```

### Design tokens

Global classes in `src/index.css`: `.wb-stack`, `.wb-details`, `.wb-panel`, `.wb-list`, kanban (`.wb-kanban-*`). Form controls use `WbInput` / `WbButton` → shadcn. Use `.wb-card` sparingly (dense forms or a single bordered table per page).

## Scripts

```bash
npm install          # first time
npm run dev          # manual dev (set VITE_SUPABASE_* yourself)
npm run build        # typecheck + production bundle
npm run preview      # preview production build
```

## Seeded users

After `go run -C scripts/service/seed . workbench`, use **Impersonate** in the workspace bar (recommended). The Password tab is off unless `INTERNAL__AUTH__SIGNUP_ENABLED` / `INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED` are `true` in `.env`; seeded accounts use password = email when those routes are enabled.

## Further reading

- [Presentation service README](../../../../../docs/source/service/presentation/service/README.md)
- [Configuration](../../../../../docs/source/service/presentation/service/configuration.md)
- [Local dev day 1](../../../../../docs/source/service/operations/local-dev-day1.md)
