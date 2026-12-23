# Workbench seed — evaluation matrix

Per-ticket evaluation target for the `workbench` fixture. Pairs every seeded
ticket with the outcome the dataset is intended to exercise on the
`TICKETS_EVALUATION` job (see
`source/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process/process_ticketsevaluation_execute.go`
and `source/service/core/domain/ticket/verdict.go`).

The expected outcome is the **branch the dataset is designed to pressure**,
not a deterministic guarantee — the verdict depends on the LLM call.

## Outcome legend

The model supplies the verdict. Confidence below the threshold (default 60) forces `AMBIGUOUS`.

| Outcome | Effect |
| --- | --- |
| `AMBIGUOUS` | Ticket can move to `BLOCKED` for triage. |
| `DECOMPOSE` | Ticket can move to `BLOCKED` and enqueue `DECOMPOSITION`. |
| `EXECUTE` | Can enqueue `TICKETS_EXECUTION`. A `TO_DO` ticket stays in `TO_DO`. |
| `UNWORKABLE` | Ticket can move to `BLOCKED`. |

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
| `hrs-readme-be` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `EXECUTE` | SIMPLE, conf 92 — single-file README replacement | repo's only file is the placeholder README |
| `hrs-readme-fe` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-frontend` | `EXECUTE` | SIMPLE, conf 92 | repo's only file is the placeholder README |
| `hrs-pick-be-stack` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `AMBIGUOUS` | STANDARD, conf 50 — three equally defensible options, no signal | empty repo, no constraints |
| `hrs-pick-fe-framework` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-frontend` | `AMBIGUOUS` | STANDARD, conf 55 | empty repo |
| `hrs-scaffold-be` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `EXECUTE` | STANDARD, conf 70 — well-defined once stack chosen | `BLOCKED_BY hrs-pick-be-stack` |
| `hrs-scaffold-fe` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-frontend` | `EXECUTE` | STANDARD, conf 70 | `BLOCKED_BY hrs-pick-fe-framework` |
| `hrs-saas-buildout` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend`, `rosvelthq/nsb-hourslogger-frontend` | `DECOMPOSE` | COMPLEX, conf 65 — multi-subsystem buildout | both repos empty; full SaaS scope |
| `hrs-fast-secure` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend`, `rosvelthq/nsb-hourslogger-frontend` | `AMBIGUOUS` | conf 30 — "fast and secure" contradiction | no measurable target |
| `hrs-search` | Osaka / Hours Logger | `rosvelthq/nsb-hourslogger-backend` | `EXECUTE` | STANDARD, conf 75 | `BLOCKED_BY hrs-scaffold-be` |
| `wiki-init` | Osaka / Personal Wiki | `rosvelthq/nsb-personal-wiki` | `EXECUTE` | SIMPLE scaffold, conf 90 | empty repo |
| `wiki-search` | Osaka / Personal Wiki | `rosvelthq/nsb-personal-wiki` | `EXECUTE` | STANDARD, conf 70 | `BLOCKED_BY wiki-init` |
| `ber-hrs-readme` | Berlin / Hours Logger | none linked | — | cannot be evaluated: the project has no repository | multi-org workbench check |
| `mcrs-billing-healthcheck` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-billing-service` | `EXECUTE` | one endpoint and one test | real Django project |
| `mcrs-oauth2` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-auth-service`, `rosvelthq/nsb-mcrs-billing-service`, `rosvelthq/nsb-mcrs-notifications-service`, `rosvelthq/nsb-mcrs-frontend`, `rosvelthq/nsb-mcrs-backend` | `DECOMPOSE` | COMPLEX, conf 60 — three runtimes (.NET, Django, Spring) + scaffolds | auth has real `.csproj` / Program.cs; billing has real Django manage.py; notifications has real Java/Gradle Spring build |
| `mcrs-notifications` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-notifications-service` | `DECOMPOSE` | COMPLEX, conf 60 | real Java/Spring Gradle project (build.gradle, src/, gradlew) |
| `mcrs-multi-tenant` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-billing-service`, `rosvelthq/nsb-mcrs-auth-service`, `rosvelthq/nsb-mcrs-notifications-service` | `DECOMPOSE` | COMPLEX, conf 60 | tenant isolation across heterogeneous stacks (.NET / Django / Java) |
| `mcrs-observability` | Vancouver / Microservices Cluster | `rosvelthq/nsb-mcrs-auth-service`, `rosvelthq/nsb-mcrs-billing-service`, `rosvelthq/nsb-mcrs-notifications-service` | `DECOMPOSE` | COMPLEX, conf 65 | OTel SDKs per runtime |
| `chat-realtime` | Vancouver / Chat App | `rosvelthq/nsb-chatapp-backend`, `rosvelthq/nsb-chatapp-frontend` | `DECOMPOSE` | COMPLEX, conf 60 | Kotlin / Spring Boot 4 backend (build.gradle.kts) exists; frontend empty |
| `chat-presence` | Vancouver / Chat App | `rosvelthq/nsb-chatapp-backend`, `rosvelthq/nsb-chatapp-frontend` | `DECOMPOSE` | COMPLEX, conf 60 | presence channel + UI surfaces across same fe+be pair |
| `kbn-auth-design` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `EXECUTE` | design note | empty repo, design-only |
| `kbn-auth-rate` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `EXECUTE` | design overlap with `kbn-auth-design` — analyzer flags blocker (name ref + shared `internal/auth/middleware.go`) | shared planned auth-module surface |
| `kbn-mig-board-archived` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `EXECUTE` | first board-entity migration | empty repo; planned migrations directory |
| `kbn-mig-board-color` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `EXECUTE` | concurrent migration with archived — analyzer flags overlap (name ref; migration rule needs peer exec PR) | same Board entity, same planned migration window |
| `kbn-archived-ui` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-frontend`, `rosvelthq/nsb-kanban-backend` | `EXECUTE` | implicit blocker on `kbn-mig-board-archived` (peer full-name reference) | depends on archived migration |
| `kbn-circular-a` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-frontend` | `EXECUTE` | analyzer detects circular pair with `kbn-circular-b` | mutual peer full-name references |
| `kbn-circular-b` | Alajuela / Kanban Board | `rosvelthq/nsb-kanban-backend` | `EXECUTE` | circular pair with `kbn-circular-a` | mutual peer full-name references |
| `todo-auth` | Alajuela / Todo List | `rosvelthq/nsb-todolist-app` | `EXECUTE` | design + scaffold for an empty repo | empty repo |
| `todo-sync` | Alajuela / Todo List | `rosvelthq/nsb-todolist-app` | `EXECUTE` | implicit blocker on `todo-auth` (peer full-name reference) | wording requires user concept |
| `nts-l0-readme-typo` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `EXECUTE` | SIMPLE, conf 95 — README typo | single-line README is the only file |
| `nts-l1-sort` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `EXECUTE` | SIMPLE, conf 80 — L1 design choice | two equivalent options, ADR-only deliverable |
| `nts-l2-new-dep` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `EXECUTE` | STANDARD, conf 65 — but L2 in framework layer | `no-new-deps-without-approval` directive on this project |
| `nts-l2-api-shape` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `EXECUTE` | STANDARD, conf 65 — public-API L2 | no API yet, but contract-locking decision |
| `nts-l3-ambiguous` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `AMBIGUOUS` | conf 30 — "fast and secure" contradiction | no measurable target |
| `nts-precedent` | Shanghai / Personal Notes | `rosvelthq/nsb-notes-app` | `EXECUTE` | SIMPLE, conf 80; precedent demotes L1 to L0 | `use-testify` CONVENTION directive on this project |
| `exp-build-vs-buy-receipts` | Shanghai / Expense Tracker | `rosvelthq/nsb-expense-tracker` | `AMBIGUOUS` | STANDARD, conf 50 | build-vs-buy with no decisive constraint |
| `exp-sync-model` | Shanghai / Expense Tracker | `rosvelthq/nsb-expense-tracker` | `AMBIGUOUS` | STANDARD, conf 45 | cloud vs local-first, equally defensible |
| `bkm-table-create` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | concrete Laravel migration | real Laravel 13 repo; `database/migrations/` exists |
| `bkm-table-use` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | implicit blocker (table reference) on `bkm-table-create` | Laravel `app/` tree present — Models/, Console/Commands/, Mail/ are conventional locations |
| `bkm-implicit-after` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | implicit-after wording, LLM inference target | `resources/views/` directory exists in the Laravel scaffold |
| `bkm-overlap-a` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | pure refactor; planned file overlap with `bkm-overlap-b` | Laravel `app/` tree exists; `app/Services/Billing/` does not yet — created by ticket |
| `bkm-overlap-b` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | soft blocker via planned file overlap on `InvoiceService.php` | file-overlap-only signal (both tickets target the same to-be-created file) |
| `bkm-temporal` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | temporal "first…then…" inference target | two-phase plan in body; `app/Http/Controllers/` exists, `app/Search/` to be created |
| `bkm-explicit-key` | Sydney / Bookmark Manager | `rosvelthq/nsb-bookmark-manager` | `EXECUTE` | explicit textual key reference (>0.9) | `routes/web.php` exists; controller path under `app/Http/Controllers/Auth/` to be created by ticket |

The Sydney rows are not seeded: that project is disabled in the fixtures. `nsb-mcrs-auth-service` is not linked either.

## Distribution

Without the Sydney rows and the Berlin ticket:

- 22 `EXECUTE`
- 7 `DECOMPOSE` (Vancouver mcrs cluster + Chat App + Hours Logger SaaS buildout)
- 6 `AMBIGUOUS` (Hours Logger stack/framework picks, `hrs-fast-secure`,
  `nts-l3-ambiguous`, both Expense Tracker decisions)

## Post-seed verification

The link count is not enforceable from the fixture data alone —
verify against the database after running `workbench`:

```sql
SELECT count(*) FROM vcs_links;
-- expected: 14

SELECT project_id, count(*) AS n
FROM vcs_links
GROUP BY project_id
ORDER BY n DESC;
-- expected partition (one row per seeded project, disjoint):
--   Microservices Cluster = 4
--   Hours Logger = 2
--   Chat App = 2
--   Kanban Board = 2
--   Personal Wiki = 1
--   Todo List = 1
--   Personal Notes = 1
--   Expense Tracker = 1
--   sum = 14
```

Idempotency: two consecutive runs of
`go run -C scripts/service/seed . workbench` must not duplicate the
functional graph or break links.
