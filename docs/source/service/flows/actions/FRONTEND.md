# Frontend — Naoki Actions / Automations (W3808)

What this PR introduces for workbench / product UI, and where to look.

## Product surfaces

| Surface | Route | File |
|---------|-------|------|
| **Admin (primary)** — enable/disable Actions + recent runs | `/app/projects/:projectId/automations` | `workbench/src/app/AppProjectAutomationsPage.tsx` |
| Link from project hub | Project detail → “Manage Actions…” | `workbench/src/app/AppProjectDetailPage.tsx` |
| **Runs ledger (dev tooling)** | `/integrations/actions` | `workbench/src/pages/ActionsPage.tsx` |
| Nav entry | Sidebar → Integrations → “Actions (runs)” | `workbench/src/components/Layout.tsx` |
| Routes wiring | — | `workbench/src/App.tsx` |

Auth / org: same workbench Settings pattern as other guided pages (`bearerToken`, `X-Organization-Id` via `apiFetch` + `withOrgHeader: true`).

## HTTP contracts (FE)

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/v1/projects/{projectId}/action-bindings` | Catalog + enabled flags → `{ items: ActionBinding[] }` |
| `PUT` | `/v1/projects/{projectId}/action-bindings/{actionKind}` | Body `{ "enabled": boolean }` |
| `GET` | `/v1/projects/{projectId}/action-runs?limit=&offset=` | Paginated runs → `Chunk` `{ items, total, offset, limit }` |

### Binding item (camelCase)

`actionKind`, `title`, `description`, `trigger`, `enabled`, `defaultEnabled`, `bound`

### Run item (camelCase)

`id`, `projectId`, `ticketId`, `actionKind`, `occurrenceKey`, `status`, `currentStep`, `jobId`, `errorCode`, `errorMessage`, `createdAt`, `updatedAt`

Statuses: `pending` \| `running` \| `succeeded` \| `failed`.

## Behavior notes for UI

- Today the catalog has **one** platform Action: `supabase_on_merge` (apply migrations after ticket accept/publish merge). Users **enable/disable**; they do **not** create custom Actions yet (tracked: `FOLLOWUP-user-authored-actions.md`).
- Missing binding row ⇒ `enabled` follows `defaultEnabled` (true for `supabase_on_merge`).
- Runs are the audit log of executions; admin is on the **project** Automations page.

## Out of this PR (FE)

- Supabase OAuth connect UI (not shipped here).
- User-authored “Create Action” form (follow-up).
