# Source tree documentation

Human-oriented documentation for code under [`source/`](../../source/). Implementation stays in the repo; **narrative docs live here** (`docs/source/`), not under `source/` except brief pointers (e.g. package `README` stubs).

| Topic | Location |
|-------|----------|
| **Architecture** — layers, rules, how to add features | [`service/architecture.md`](./service/architecture.md) |
| **Domain model** — entities, state machine, cascade rules | [`service/domain.md`](./service/domain.md) |
| **HTTP API reference** — all routes, auth, scoping | [`service/api.md`](./service/api.md) |
| Presentation HTTP API (E2E tests, route coverage matrix) | [`service/presentation/service/`](./service/presentation/service/README.md) |
| Dev / staging / prod (GitHub App, secrets, DB isolation) | [`service/environments.md`](./service/environments.md) |
