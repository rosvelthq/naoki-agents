# End-to-end flows

Each document here traces one flow from its outside trigger (an HTTP request, a webhook, a scheduled worker) through use cases, ports, and adapters, all the way to persisted state and outbound effects.

Start with **ticket-evaluation** — it touches every layer and is the flow the whole service is currently built around.

| Flow | Trigger | Read this if… |
|---|---|---|
| [ticket-evaluation.md](./ticket-evaluation.md) | `POST /v1/tickets/{id}/transition` to `TODO` | you want the single end-to-end example. |
| [job-queue.md](./job-queue.md) | Worker pool polling | you need to understand retries, lock keys, or idempotency. |
| [github-integration.md](./github-integration.md) | `POST /v1/integrations/github/install/start`, webhooks, user OAuth | you are wiring a new repo or debugging a webhook. |
| [naokifile-evaluation.md](./naokifile-evaluation.md) | `NAOKIFILE_EVALUATION` job | you are debugging image builds for a linked repo or the agentic NAOKIFILE drafter. |
