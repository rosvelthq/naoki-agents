# Source tree documentation

Human-oriented documentation for code under [`source/`](../../source/). Implementation stays in the repo; **narrative docs live here** (`docs/source/`), not under `source/` except brief pointers (e.g. package `README` stubs).

Start with the service landing page:

| Topic | Location |
|-------|----------|
| **Service overview** — what the service does, map of all docs, glossary | [`service/README.md`](./service/README.md) |
| **Architecture** — layers, rules, how to add features | [`service/architecture.md`](./service/architecture.md) |
| **Source layout** — what lives in each directory | [`service/layout.md`](./service/layout.md) |
| **Domain model** — entities, state machine, cascade rules | [`service/domain.md`](./service/domain.md) |
| **Business rules** — non-obvious rules embedded in the code | [`service/business-rules.md`](./service/business-rules.md) |
| **Data model** — tables, relations, indexes | [`service/data-model.md`](./service/data-model.md) |
| **End-to-end flows** — requests traced through every layer | [`service/flows/`](./service/flows/README.md) |
| **HTTP API reference** — all routes, auth, scoping | [`service/api.md`](./service/api.md) |
| Presentation HTTP API (E2E tests, route coverage matrix) | [`service/presentation/service/`](./service/presentation/service/README.md) |
| Dev / staging / prod (GitHub App, secrets, DB isolation) | [`service/environments.md`](./service/environments.md) |
