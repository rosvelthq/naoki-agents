# Naoki service — flow documentation

This tree explains **what the API and background workers actually do**, step by step, aligned with the Go code. It is for anyone tracing behavior—onboarding, debugging, or reviewing a change—not for a route list alone.

## How it is organized

**One real entry point → one markdown file.** Each doc follows the request (or job) from the wire through middleware, handlers, use cases, adapters, and side effects (database rows, queued jobs, external calls). File names describe the action (`create-project.md`, `run-ticket-evaluation.md`), not the HTTP path.

| What | Count | Where |
|------|-------|--------|
| HTTP routes | **89** | `flows/{module}/` |
| Jobs and background workers | **11** | `flows/jobs/` |
| **Total** | **100** | |

Extra reference (not counted above): [request-context.md](auth/request-context.md), [otp-only-production.md](auth/otp-only-production.md).

## Where to start

1. **[health-check.md](runtime/health-check.md)** — public route, no auth, no use case; good template for “how a flow doc reads.”
2. **[request-context.md](auth/request-context.md)** — Bearer token and `X-Organization-Id` on protected `/v1/*` traffic.
3. **[otp-only-production.md](auth/otp-only-production.md)** — OTP default; optional password routes via `INTERNAL__AUTH__*`.
4. **[transition-ticket-status.md](tickets/transition-ticket-status.md)** → **[run-ticket-evaluation.md](jobs/run-ticket-evaluation.md)** — moving a ticket to TODO and kicking off the agent pipeline.

### Flagship background pipeline

When a ticket is ready for Naoki to work on it, work moves through queued jobs (each has its own doc under `jobs/`):

```text
transition (HTTP) → TICKETS_EVALUATION → DECOMPOSITION (if complex)
                                    → TICKETS_EXECUTION → CODE_REVIEW → (merge) → DONE
```

CODE_REVIEW delivery rules (when DONE is allowed, reject handling, agentic): [domain/continuous-delivery.md](../domain/continuous-delivery.md).

Repos need a built image first: **NAOKIFILE_EVALUATION** runs after link/create repo or a default-branch push (webhook). **SEND_EMAIL** delivers invite mail; the push worker and evaluation reaper are long-running goroutines documented separately.

## Product map (modules)

Short guide to what each folder covers. Tables below link every route and job to its flow file.

| Module | Role |
|--------|------|
| **runtime** | Liveness probe for orchestrators. |
| **auth** | OTP login, refresh, logout; optional password signup/login via env flags — [otp-only-production](auth/otp-only-production.md). |
| **organizations** | Organization CRUD, members, invites, org roles. |
| **billing** | Plans, entitlements, Checkout, Customer Portal, Stripe webhooks. Gated by `INTERNAL__BILLING__ENABLED`. |
| **roles** | Project role definitions (read-only catalog). |
| **projects** | Project lifecycle, members, directives, per-repository variables, declared runtime requirements. |
| **vcs** | GitHub: templates and repo creation (`repositories/`), App install and OAuth (`integrations/`), inbound webhooks (`webhooks/`). Same domain as `usecases/vcs/` and `vcs_*` tables. |
| **tickets** | Trackers, tickets, status transitions, members, labels, relations, discussion threads, variable overlays, runtime prefs. |
| **actions** | Naoki Automations (W3808): runs + bindings; FE note [FRONTEND](actions/FRONTEND.md); user-authored defs tracked in [FOLLOWUP-user-authored-actions](actions/FOLLOWUP-user-authored-actions.md). |
| **assistant chat** | Read-only assistant chat with persisted conversation history and SSE send flow. |
| **jobs** | Workers that run evaluation, decomposition, execution, code review, NAOKIFILE builds, email, billing seat sync, push queue, container reaper. |
| **operations** | Operator-secret-protected App Vars reload and LLM usage reconciliation. |

**Code anchors:** routes are registered in `source/service/adapters/httpapi/platform/routes.go`; OpenAPI lives under `adapters/httpapi/platform/docs/openapi.yaml`. The process starts from `presentation/service/main.go` (bootstrap + background goroutines).

---

## HTTP routes — 88

### runtime — health (1)

| # | Method | Path | Flow |
|---|--------|------|------|
| 1 | GET | `/healthz` | [health-check](runtime/health-check.md) |

### auth — identity (3 public + 2 protected)

Sign in via email OTP, refresh tokens, logout, and list organizations. Password signup/login are **off by default** (`INTERNAL__AUTH__*` flags) — see [otp-only-production](auth/otp-only-production.md).

| # | Method | Path | Flow |
|---|--------|------|------|
| 2 | POST | `/v1/auth/refresh` | [refresh-session](auth/refresh-session.md) |
| 3 | POST | `/v1/auth/otp` | [send-otp](auth/send-otp.md) |
| 4 | POST | `/v1/auth/otp/verify` | [verify-otp](auth/verify-otp.md) |
| 5 | POST | `/v1/auth/logout` | [logout-session](auth/logout-session.md) *(Bearer)* |
| 6 | GET | `/v1/me/organizations` | [list-my-organizations](auth/list-my-organizations.md) *(Bearer)* |

Optional (env-gated, not in route count): `POST /v1/auth/signup` ([register-account](auth/register-account.md)), `POST /v1/auth/login` ([login-account](auth/login-account.md)).

### billing — plans, entitlements, Stripe (5 org/auth + 1 public)

Registered only when `INTERNAL__BILLING__ENABLED=true`. Checkout/Portal/subscription are owner-only; entitlements are any member; plans are auth-only; webhook is public + Stripe signature.

| # | Method | Path | Flow |
|---|--------|------|------|
| 81 | GET | `/v1/billing/plans` | [list-billing-plans](billing/list-billing-plans.md) *(Bearer)* |
| 82 | GET | `/v1/billing/entitlements` | [get-billing-entitlements](billing/get-billing-entitlements.md) |
| 83 | GET | `/v1/billing/subscription` | [get-billing-subscription](billing/get-billing-subscription.md) *(owner)* |
| 84 | POST | `/v1/billing/checkout` | [start-billing-checkout](billing/start-billing-checkout.md) *(owner)* |
| 85 | POST | `/v1/billing/portal` | [start-billing-portal](billing/start-billing-portal.md) *(owner)* |
| 86 | POST | `/v1/webhooks/stripe` | [receive-stripe-webhook](billing/receive-stripe-webhook.md) *(public)* |

### operations — internal runtime (1)

Uses `X-Appvars-Reload-Secret`; an empty process-level boot secret disables it.

| # | Method | Path | Flow |
|---|--------|------|------|
| 87 | POST | `/internal/appvars/reload` | [reload-appvars](operations/reload-appvars.md) |

### organizations — Organization and membership (10)

Create and manage the organization, members, invites, and org-level role names.

| # | Method | Path | Flow |
|---|--------|------|------|
| 7 | POST | `/v1/organizations` | [create-organization](organizations/create-organization.md) |
| 8 | GET | `/v1/organizations` | [get-current-organization](organizations/get-current-organization.md) |
| 9 | PATCH | `/v1/organizations` | [update-organization](organizations/update-organization.md) |
| 10 | DELETE | `/v1/organizations` | [delete-organization](organizations/delete-organization.md) |
| 11 | GET | `/v1/organizations/roles` | [list-organization-roles](organizations/list-organization-roles.md) |
| 12 | GET | `/v1/organizations/members` | [list-organization-members](organizations/list-organization-members.md) |
| 13 | POST | `/v1/organizations/members/invite` | [invite-organization-member](organizations/invite-organization-member.md) |
| 14 | PATCH | `/v1/organizations/members/{accountId}` | [update-organization-member](organizations/update-organization-member.md) |
| 15 | DELETE | `/v1/organizations/members/{accountId}` | [remove-organization-member](organizations/remove-organization-member.md) |
| 16 | POST | `/v1/invites/{token}/accept` | [accept-organization-invite](organizations/accept-organization-invite.md) |

### roles — project RBAC catalog (1)

| # | Method | Path | Flow |
|---|--------|------|------|
| 17 | GET | `/v1/projects/roles` | [list-project-roles](roles/list-project-roles.md) |

### vcs — GitHub (14)

One product domain (shared `vcs_*` tables and `usecases/vcs/`). Three doc folders by API surface.

#### repositories — templates and new repos (4)

Browse starter templates and enqueue repository creation from a template.

| # | Method | Path | Flow |
|---|--------|------|------|
| 18 | GET | `/v1/templates` | [list-templates](vcs/repositories/list-templates.md) |
| 19 | GET | `/v1/templates/{packageId}` | [get-template-package](vcs/repositories/get-template-package.md) |
| 20 | GET | `/v1/templates/{packageId}/versions` | [list-template-versions](vcs/repositories/list-template-versions.md) |
| 21 | POST | `/v1/projects/{projectId}/repositories/initialize` | [create-repository-from-template](vcs/repositories/create-repository-from-template.md) |

#### integrations — install, OAuth, links (9)

Install the GitHub App, complete user OAuth, list installations and repositories, and attach a repo to a project.

| # | Method | Path | Flow |
|---|--------|------|------|
| 22 | POST | `/v1/integrations/github/install/start` | [start-github-app-install](vcs/integrations/start-github-app-install.md) |
| 23 | GET | `/v1/integrations/github/install/callback` | [complete-github-app-install](vcs/integrations/complete-github-app-install.md) |
| 24 | POST | `/v1/integrations/github/oauth/complete` | [complete-github-user-oauth](vcs/integrations/complete-github-user-oauth.md) |
| 25 | GET | `/v1/integrations/github/oauth/callback` | [redirect-github-oauth-callback](vcs/integrations/redirect-github-oauth-callback.md) |
| 26 | POST | `/v1/integrations/github/oauth/start` | [start-github-user-oauth](vcs/integrations/start-github-user-oauth.md) |
| 27 | GET | `/v1/integrations/github/user/installations` | [list-github-user-installations](vcs/integrations/list-github-user-installations.md) |
| 28 | GET | `/v1/integrations/github/user/installations/{installationId}/repositories` | [list-installation-repositories](vcs/integrations/list-installation-repositories.md) |
| 29 | POST | `/v1/projects/{projectId}/repository-links` | [link-repository-to-project](vcs/integrations/link-repository-to-project.md) |
| 30 | GET | `/v1/projects/{projectId}/repository-links` | [list-project-repository-links](vcs/integrations/list-project-repository-links.md) |

#### webhooks — GitHub → Naoki (1)

| # | Method | Path | Flow |
|---|--------|------|------|
| 31 | POST | `/v1/webhooks/github` | [receive-github-webhook](vcs/webhooks/receive-github-webhook.md) |

### projects — workspace configuration (15)

Projects, membership, agent directives, per-repository variables, and declared runtime requirements for eval/execution images.

| # | Method | Path | Flow |
|---|--------|------|------|
| 32 | POST | `/v1/projects` | [create-project](projects/create-project.md) |
| 33 | GET | `/v1/projects` | [list-projects](projects/list-projects.md) |
| 34 | GET | `/v1/projects/{projectId}` | [get-project](projects/get-project.md) |
| 35 | DELETE | `/v1/projects/{projectId}` | [delete-project](projects/delete-project.md) |
| 36 | GET | `/v1/projects/{projectId}/members` | [list-project-members](projects/list-project-members.md) |
| 37 | POST | `/v1/projects/{projectId}/members` | [add-project-member](projects/add-project-member.md) |
| 38 | PATCH | `/v1/projects/{projectId}/members/{accountId}` | [update-project-member](projects/update-project-member.md) |
| 39 | DELETE | `/v1/projects/{projectId}/members/{accountId}` | [remove-project-member](projects/remove-project-member.md) |
| 40 | POST | `/v1/projects/{projectId}/directives` | [add-project-directives](projects/add-project-directives.md) |
| 41 | GET | `/v1/projects/{projectId}/directives` | [list-project-directives](projects/list-project-directives.md) |
| 42 | DELETE | `/v1/projects/{projectId}/directives/{directiveId}` | [remove-project-directive](projects/remove-project-directive.md) |
| 43 | GET | `/v1/projects/{projectId}/repositories/{repositoryId}/variables` | [list-project-variables](projects/list-project-variables.md) |
| 44 | PUT | `/v1/projects/{projectId}/repositories/{repositoryId}/variables/{name}` | [upsert-project-variable](projects/upsert-project-variable.md) |
| 45 | DELETE | `/v1/projects/{projectId}/repositories/{repositoryId}/variables/{name}` | [delete-project-variable](projects/delete-project-variable.md) |
| 46 | GET | `/v1/projects/{projectId}/declared_requirements` | [get-declared-runtime-requirements](projects/get-declared-runtime-requirements.md) |

### tickets — work items and discussion (26)

Trackers, tickets, workflow transitions (including enqueueing evaluation), member (people) assignees, labels, relations, threads, variable overlays, and runtime prefs.

| # | Method | Path | Flow |
|---|--------|------|------|
| 47 | GET | `/v1/projects/{projectId}/ticket-trackers` | [list-project-ticket-trackers](tickets/list-project-ticket-trackers.md) |
| 48 | GET | `/v1/ticket-trackers/{ticketTrackerId}` | [get-ticket-tracker](tickets/get-ticket-tracker.md) |
| 49 | DELETE | `/v1/ticket-trackers/{ticketTrackerId}` | [delete-ticket-tracker](tickets/delete-ticket-tracker.md) |
| 50 | POST | `/v1/ticket-trackers/{ticketTrackerId}/tickets` | [create-ticket](tickets/create-ticket.md) |
| 51 | GET | `/v1/ticket-trackers/{ticketTrackerId}/tickets` | [list-tickets-by-tracker](tickets/list-tickets-by-tracker.md) |
| 52 | GET | `/v1/tickets/{ticketId}` | [get-ticket](tickets/get-ticket.md) |
| 53 | PATCH | `/v1/tickets/{ticketId}` | [update-ticket](tickets/update-ticket.md) |
| 54 | DELETE | `/v1/tickets/{ticketId}` | [delete-ticket](tickets/delete-ticket.md) |
| 55 | POST | `/v1/tickets/{ticketId}/transition` | [transition-ticket-status](tickets/transition-ticket-status.md) |
| 67 | POST | `/v1/tickets/{ticketId}/git-sync` | [enqueue-git-sync](tickets/enqueue-git-sync.md) |
| 56 | POST | `/v1/tickets/{ticketId}/members` | [assign-ticket-member](tickets/assign-ticket-member.md) |
| 57 | GET | `/v1/tickets/{ticketId}/members` | [list-ticket-members](tickets/list-ticket-members.md) |
| 58 | DELETE | `/v1/tickets/{ticketId}/members/{accountId}` | [unassign-ticket-member](tickets/unassign-ticket-member.md) |
| 59 | POST | `/v1/tickets/{ticketId}/labels` | [add-ticket-label](tickets/add-ticket-label.md) |
| 60 | GET | `/v1/tickets/{ticketId}/labels` | [list-ticket-labels](tickets/list-ticket-labels.md) |
| 61 | DELETE | `/v1/tickets/{ticketId}/labels` | [remove-ticket-label](tickets/remove-ticket-label.md) |
| 62 | POST | `/v1/tickets/{ticketId}/relations` | [add-ticket-relation](tickets/add-ticket-relation.md) |
| 63 | GET | `/v1/tickets/{ticketId}/relations` | [list-ticket-relations](tickets/list-ticket-relations.md) |
| 64 | DELETE | `/v1/tickets/{ticketId}/relations/{relationId}` | [remove-ticket-relation](tickets/remove-ticket-relation.md) |
| 65 | POST | `/v1/tickets/{ticketId}/threads` | [create-ticket-thread](tickets/create-ticket-thread.md) |
| 66 | GET | `/v1/tickets/{ticketId}/threads` | [list-ticket-threads](tickets/list-ticket-threads.md) |
| 67 | POST | `/v1/threads/{threadId}/messages` | [create-thread-message](tickets/create-thread-message.md) |
| 68 | GET | `/v1/threads/{threadId}/messages` | [list-thread-messages](tickets/list-thread-messages.md) |
| 69 | GET | `/v1/tickets/{ticketId}/variable-overlays` | [list-ticket-variable-overlays](tickets/list-ticket-variable-overlays.md) |
| 70 | PUT | `/v1/tickets/{ticketId}/variable-overlays/{repositoryId}/{name}` | [upsert-ticket-variable-overlay](tickets/upsert-ticket-variable-overlay.md) |
| 71 | DELETE | `/v1/tickets/{ticketId}/variable-overlays/{repositoryId}/{name}` | [delete-ticket-variable-overlay](tickets/delete-ticket-variable-overlay.md) |
| 72 | PATCH | `/v1/tickets/{ticketId}/runtime-vars` | [patch-ticket-runtime-vars](tickets/patch-ticket-runtime-vars.md) |

### assistant chat — conversations and send (8)

| # | Method | Path | Flow |
|---|--------|------|------|
| 73 | POST | `/v1/chat/conversations` | [assistant-chat-send](assistant-chat-send.md) |
| 74 | GET | `/v1/chat/conversations` | [assistant-chat-send](assistant-chat-send.md) |
| 75 | GET | `/v1/chat/conversations/{id}` | [assistant-chat-send](assistant-chat-send.md) |
| 76 | PATCH | `/v1/chat/conversations/{id}` | [assistant-chat-send](assistant-chat-send.md) |
| 77 | DELETE | `/v1/chat/conversations/{id}` | [assistant-chat-send](assistant-chat-send.md) |
| 78 | GET | `/v1/chat/conversations/{id}/messages` | [assistant-chat-send](assistant-chat-send.md) |
| 79 | GET | `/v1/chat/conversations/{id}/messages/{mid}` | [assistant-chat-send](assistant-chat-send.md) |
| 80 | POST | `/v1/chat/conversations/{id}/messages` | [assistant-chat-send](assistant-chat-send.md) |

### interactive sessions — interrupt and inbound (cross-cutting)

| Method | Path | Flow |
|--------|------|------|
| POST | `/v1/sessions/{ticketId}/interrupt` | [session-interrupt-and-inbound](tickets/session-interrupt-and-inbound.md) |
| POST | `/v1/sessions/{ticketId}/inbound` | [session-interrupt-and-inbound](tickets/session-interrupt-and-inbound.md) |
| POST | `/v1/sessions/{ticketId}/inbound/pressure` | [session-interrupt-and-inbound](tickets/session-interrupt-and-inbound.md) |
| GET / PATCH / DELETE | `/v1/sessions/{ticketId}/inbound[/{inboundId}]` | [session-interrupt-and-inbound](tickets/session-interrupt-and-inbound.md) |

---

## Background entry points — 11

These are not HTTP handlers; they are job kinds in `orc_jobs` or goroutines started from `main.go`.

| # | What runs | Flow | Typical trigger |
|---|-----------|------|-----------------|
| J1 | `TICKETS_EVALUATION` | [run-ticket-evaluation](jobs/run-ticket-evaluation.md) | Ticket moved to TODO |
| J2 | `DECOMPOSITION` | [run-ticket-decomposition](jobs/run-ticket-decomposition.md) | Evaluation marks ticket complex |
| J3 | `TICKETS_EXECUTION` | [run-ticket-execution](jobs/run-ticket-execution.md) | Evaluation approves implementation |
| J4 | `CODE_REVIEW` | [run-code-review](jobs/run-code-review.md) | Execution opens a PR |
| J5 | `NAOKIFILE_EVALUATION` | [run-naokifile-evaluation](jobs/run-naokifile-evaluation.md) | Repo linked, created, or default-branch push |
| J6 | `SEND_EMAIL` | [send-invite-email](jobs/send-invite-email.md) | Organization invite sent |
| J7 | `BILLING_SEAT_SYNC` | [sync-billing-seats](jobs/sync-billing-seats.md) | Member accepted or removed |
| J8 | `OUTBOUND_CHECK` | [run-outbound-check](jobs/run-outbound-check.md) | Ticket status transition (cascade move) |
| J9 | Push worker | [process-github-push-queue](jobs/process-github-push-queue.md) | Webhook push (queue stub today) |
| J10 | Evaluation reaper | [reap-evaluation-containers](jobs/reap-evaluation-containers.md) | Stale eval containers while worker runs |
| J11 | `GIT_SYNC_BASE` | [run-git-sync-base](jobs/run-git-sync-base.md) | User confirms behind CTA (`POST …/git-sync`) |

---

## Maintainer checks

Confirm the tree still matches the router:

- **87** catalogued HTTP routes in this README (OTP-only default; password auth flows are extra docs; includes `POST …/git-sync`).
- **94** HTTP flow markdown files under `flows/` (includes optional password-auth flows).
- **11** job flow files under `flows/jobs/`.

```bash
find docs/source/service/flows -name '*.md' \
  ! -path '*/jobs/*' ! -path '*/_meta/*' ! -name 'request-context.md' \
  ! -name 'README.md' | wc -l   # expect 94

find docs/source/service/flows/jobs -name '*.md' | wc -l   # expect 11
```
