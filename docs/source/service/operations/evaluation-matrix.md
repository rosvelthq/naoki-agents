# Workbench seed — evaluation matrix

Per-ticket evaluation target for the `workbench` fixture. Pairs every seeded
ticket with the outcome the dataset is intended to exercise on the
`TICKETS_EVALUATION` job (see
`source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/process_ticketsevaluation_execute.go`
and `source/service/core/domain/ticket/verdict.go`).

The expected outcome is the **branch the dataset is designed to pressure**,
not a deterministic guarantee — the verdict depends on the LLM call.

## Outcome legend

| Outcome | Condition (see `DeriveVerdict`) | Effect |
| --- | --- | --- |
| `AMBIGUOUS` | `confidence < threshold` (default 60) | ticket → `BLOCKED` (questions / weak signal) |
| `COMPLEX` | complexity `COMPLEX` with `confidence ≥ threshold` | ticket → `BLOCKED` + `DECOMPOSITION` job |
| `MEDIUM_OR_LOWER` | `SIMPLE` / `STANDARD` with `confidence ≥ threshold` | `EXECUTION` enqueued; ticket stays `TODO` |

## Repo state baseline

| Repo (`rosvelthq/…`) | State |
| --- | --- |
| `nsb-bookmark-manager` | PHP / Laravel 13 (composer.json, app/, routes/, database/migrations/, config/, tests/, phpunit.xml) |
| `nsb-chatapp-backend` | Kotlin / Spring Boot 4 (build.gradle.kts, JUnit5, Jackson Kotlin module) |
| `nsb-mcrs-auth-service` | C# / .NET 4.7.2 / Owin (`NsbAuthService.csproj`, `Microsoft.AspNet.WebApi.Owin`) |
| `nsb-mcrs-billing-service` | Python / Django (`requirements.txt: Django>=4.2,<5`, manage.py) |
| `nsb-mcrs-notifications-service` | Java / Gradle Spring (build.gradle, src/, gradlew) |
| Other 11 repos | README-only stubs (`# nsb-<name>`) |

No repo currently ships a NAOKIFILE — tickets that reference specific files
(e.g. `app/Services/Billing/InvoiceService.php`,
`app/Http/Controllers/Auth/OAuthCallbackController.php`,
`app/Models/UserBilling.php`) are creating those files under the existing
directory conventions, not editing pre-existing ones.

## Matrix

| ticket_key | tenant / project | repos (`owner/name`) | expected | why | executability evidence |
| --- | --- | --- | --- | --- | --- |
| `hrs-readme-be` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `MEDIUM_OR_LOWER` | SIMPLE, conf 92 — single-file README replacement | repo's only file is the placeholder README |
| `hrs-readme-fe` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-frontend` | `MEDIUM_OR_LOWER` | SIMPLE, conf 92 | repo's only file is the placeholder README |
| `hrs-naokifile-root` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `MEDIUM_OR_LOWER` | STANDARD, conf 75 — NAOKIFILE + NAOKIENVIRONMENT bootstrap | empty stub repo; README-only until NAOKIFILE lands |
| `hrs-pick-be-stack` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `AMBIGUOUS` | STANDARD, conf 50 — three equally defensible options, no signal | empty repo, no constraints |
| `hrs-pick-fe-framework` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-frontend` | `AMBIGUOUS` | STANDARD, conf 55 | empty repo |
| `hrs-scaffold-be` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `MEDIUM_OR_LOWER` | STANDARD, conf 70 — well-defined once stack chosen | `BLOCKED_BY hrs-pick-be-stack` |
| `hrs-scaffold-fe` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-frontend` | `MEDIUM_OR_LOWER` | STANDARD, conf 70 | `BLOCKED_BY hrs-pick-fe-framework` |
| `hrs-saas-buildout` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend`, `rosvelthq/nsb-hourslogger-frontend` | `COMPLEX` | COMPLEX, conf 65 — multi-subsystem buildout | both repos empty; full SaaS scope |
| `hrs-fast-secure` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend`, `rosvelthq/nsb-hourslogger-frontend` | `AMBIGUOUS` | conf 30 — "fast and secure" contradiction | no measurable target |
| `hrs-search` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `MEDIUM_OR_LOWER` | STANDARD, conf 75 | `BLOCKED_BY hrs-scaffold-be` |
| `wiki-init` | Osaka / Personal Wiki | `rosvelthq/nsb-personal-wiki` | `MEDIUM_OR_LOWER` | SIMPLE scaffold, conf 90 | empty repo |
| `wiki-search` | Osaka / Personal Wiki | `rosvelthq/nsb-personal-wiki` | `MEDIUM_OR_LOWER` | STANDARD, conf 70 | `BLOCKED_BY wiki-init` |
| `mcrs-oauth2` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-auth-service`, `rosvelthq/nsb-mcrs-billing-service`, `rosvelthq/nsb-mcrs-notifications-service`, `rosvelthq/nsb-mcrs-frontend`, `rosvelthq/nsb-mcrs-backend` | `COMPLEX` | COMPLEX, conf 60 — three runtimes (.NET, Django, Spring) + scaffolds | auth has real `.csproj` / Program.cs; billing has real Django manage.py; notifications has real Java/Gradle Spring build |
| `mcrs-notifications` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-notifications-service` | `COMPLEX` | COMPLEX, conf 60 | real Java/Spring Gradle project (build.gradle, src/, gradlew) |
| `mcrs-multi-tenant` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-billing-service`, `rosvelthq/nsb-mcrs-auth-service`, `rosvelthq/nsb-mcrs-notifications-service` | `COMPLEX` | COMPLEX, conf 60 | tenant isolation across heterogeneous stacks (.NET / Django / Java) |
| `mcrs-observability` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-auth-service`, `rosvelthq/nsb-mcrs-billing-service`, `rosvelthq/nsb-mcrs-notifications-service` | `COMPLEX` | COMPLEX, conf 65 | OTel SDKs per runtime |
| `chat-realtime` | Vancouver / Chat App | `rosvelthq/nsb-chatapp-backend`, `rosvelthq/nsb-chatapp-frontend` | `COMPLEX` | COMPLEX, conf 60 | Kotlin / Spring Boot 4 backend (build.gradle.kts) exists; frontend empty |
| `chat-presence` | Vancouver / Chat App | `rosvelthq/nsb-chatapp-backend`, `rosvelthq/nsb-chatapp-frontend` | `COMPLEX` | COMPLEX, conf 60 | presence channel + UI surfaces across same fe+be pair |
| `kbn-auth-design` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `MEDIUM_OR_LOWER` | design note | empty repo, design-only |
| `kbn-auth-rate` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `MEDIUM_OR_LOWER` | design overlap with `kbn-auth-design` — analyzer flags blocker (name ref + shared `internal/auth/middleware.go`) | shared planned auth-module surface |
| `kbn-mig-board-archived` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `MEDIUM_OR_LOWER` | first board-entity migration | empty repo; planned migrations directory |
| `kbn-mig-board-color` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `MEDIUM_OR_LOWER` | concurrent migration with archived — analyzer flags overlap (name ref; migration rule needs peer exec PR) | same Board entity, same planned migration window |
| `kbn-archived-ui` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-frontend`, `rosvelthq/nsb-kanban-backend` | `MEDIUM_OR_LOWER` | implicit blocker on `kbn-mig-board-archived` (peer full-name reference) | depends on archived migration |
| `kbn-circular-a` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-frontend` | `MEDIUM_OR_LOWER` | analyzer detects circular pair with `kbn-circular-b` | mutual peer full-name references |
| `kbn-circular-b` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `MEDIUM_OR_LOWER` | circular pair with `kbn-circular-a` | mutual peer full-name references |
| `todo-auth` | Alajuela / Todo List | `rosvelthq/nsb-todolist-app` | `MEDIUM_OR_LOWER` | design + scaffold for an empty repo | empty repo |
| `todo-sync` | Alajuela / Todo List | `rosvelthq/nsb-todolist-app` | `MEDIUM_OR_LOWER` | implicit blocker on `todo-auth` (peer full-name reference) | wording requires user concept |
| `nts-l0-readme-typo` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `MEDIUM_OR_LOWER` | SIMPLE, conf 95 — README typo | single-line README is the only file |
| `nts-l1-sort` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `MEDIUM_OR_LOWER` | SIMPLE, conf 80 — L1 design choice | two equivalent options, ADR-only deliverable |
| `nts-l2-new-dep` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `MEDIUM_OR_LOWER` | STANDARD, conf 65 — but L2 in framework layer | `no-new-deps-without-approval` directive on this project |
| `nts-l2-api-shape` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `MEDIUM_OR_LOWER` | STANDARD, conf 65 — public-API L2 | no API yet, but contract-locking decision |
| `nts-l3-ambiguous` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `AMBIGUOUS` | conf 30 — "fast and secure" contradiction | no measurable target |
| `nts-precedent` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `MEDIUM_OR_LOWER` | SIMPLE, conf 80; precedent demotes L1 to L0 | `use-testify` CONVENTION directive on this project |
| `exp-build-vs-buy-receipts` | Shanghai / Expense Tracker | `rosvelthq/nsb-expense-tracker` | `AMBIGUOUS` | STANDARD, conf 50 | build-vs-buy with no decisive constraint |
| `exp-sync-model` | Shanghai / Expense Tracker | `rosvelthq/nsb-expense-tracker` | `AMBIGUOUS` | STANDARD, conf 45 | cloud vs local-first, equally defensible |
| `bkm-table-create` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | concrete Laravel migration | real Laravel 13 repo; `database/migrations/` exists |
| `bkm-table-use` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | implicit blocker (table reference) on `bkm-table-create` | Laravel `app/` tree present — Models/, Console/Commands/, Mail/ are conventional locations |
| `bkm-implicit-after` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | implicit-after wording, LLM inference target | `resources/views/` directory exists in the Laravel scaffold |
| `bkm-overlap-a` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | pure refactor; planned file overlap with `bkm-overlap-b` | Laravel `app/` tree exists; `app/Services/Billing/` does not yet — created by ticket |
| `bkm-overlap-b` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | soft blocker via planned file overlap on `InvoiceService.php` | file-overlap-only signal (both tickets target the same to-be-created file) |
| `bkm-temporal` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | temporal "first…then…" inference target | two-phase plan in body; `app/Http/Controllers/` exists, `app/Search/` to be created |
| `bkm-explicit-key` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `MEDIUM_OR_LOWER` | explicit textual key reference (>0.9) | `routes/web.php` exists; controller path under `app/Http/Controllers/Auth/` to be created by ticket |

## Distribution

- 29 `MEDIUM_OR_LOWER`
- 7 `COMPLEX` (Vancouver mcrs cluster + Chat App + Hours Logger SaaS buildout)
- 6 `AMBIGUOUS` (Hours Logger stack/framework picks, `hrs-fast-secure`,
  `nts-l3-ambiguous`, both Expense Tracker decisions)

## Post-seed verification

The 16-link DoD requirement is not enforceable from the fixture data alone —
verify against the database after running `workbench`:

```sql
SELECT count(*) FROM vcs_repository_links;
-- expected: 16

SELECT project_id, count(*) AS n
FROM vcs_repository_links
GROUP BY project_id
ORDER BY n DESC;
-- expected partition (one row per seeded project, disjoint):
--   Microservices Cluster = 5
--   Hours Logger = 2
--   Chat App = 2
--   Kanban Board = 2
--   Personal Wiki = 1
--   Todo List = 1
--   Personal Notes = 1
--   Expense Tracker = 1
--   Bookmark Manager = 1
--   sum = 16
```

Idempotency: two consecutive runs of
`go run -C scripts/service/seed . workbench` must not duplicate the
functional graph or break links.
