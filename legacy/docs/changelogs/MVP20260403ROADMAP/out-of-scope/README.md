# Out of scope — MVP 2026-04-03

Items deferred from MVP. Ordered roughly by expected priority.

---

## 1. Conversations persistence

Persist every LLM turn in service (PostgreSQL). Enables: reportability, debugging, audit trail, multi-device visibility.

Schema: `conversations` → `conversation_threads` → `conversation_messages`.
Threads are created on context compaction. Each thread holds a `context_summary`.

Endpoints:
```
POST /v1/jobs/{id}/threads
GET  /v1/jobs/{id}/conversations
GET  /v1/conversations/{id}/messages
```

Dependency: needed before muttsu engine (which requires inter-phase state tracking).

## 2. Muttsu engine

6-phase pipeline: ingestion → exploration → synthesis → planning → implementation → verification.

Requires conversations (one per phase). Requires checkpoints for inter-phase state.

Migration: `src/adapters/resolutionengine/muttsu1` → `source/client/core/application/services/engine/muttsu010101`

## 3. Checkpoints

Resume jobs mid-execution. Store plan_snapshot, progress_summary, key_decisions per phase.

Currently: if client dies → job goes stale → full restart.
With checkpoints: client reconnects → resumes from last phase.

## 4. Multi-tenant RLS

Supabase RLS policies are deny-all. Need real policies scoped by organization membership.

## 5. Rate limiting

Per organization? Per project? Per client? Impacts how LLM proxy distributes calls.

## 6. Billing / metering

Aggregate `tokens_used` by org/project. Track costs per LLM provider.

## 7. Attestation / anti-tamper

- Remote attestation of client binary
- Anti-debugging detection
- Integrity self-checks
- Signed tool call results
- License server validation

## 8. Auto-resolve

Events from trackers automatically trigger jobs without user intervention. Toggle per project.

Requires: robust event infrastructure, confidence in engine reliability.

## 9. Additional issue trackers

- Linear (requires OAuth2)
- Jira (requires OAuth2)
- GitHub Issues (GitHub App token)

Notion is MVP (pending public integration).

## 10. Additional LLM providers

Anthropic and OpenAI adapters exist in `src/`. Migration follows same pattern as DeepSeek.

## 11. Search tool providers

- Brave Search
- DuckDuckGo
- MCP beta tools

Scaffolded in `source/client/core/application/services/tools/` but not implemented.

## 12. Multi-repo support

MultiRepo tool provider: virtual `switch_repository` / `list_repositories` tools. Active repo concept.

Exists in `src/adapters/toolprovider/multirepo/`. Deferred until single-repo flow is solid.

## 13. Keychain token storage

Replace SQLite token storage with OS keychain (macOS Keychain, Linux secret-service). Client code already behind interface for this migration.

---

## Stubs that exist but won't be touched in MVP

These are scaffolded in source/ but stay as stubs:

### Service
- `adapters/llmclient/anthropic/`, `openai/` — only DeepSeek for MVP
- `adapters/issuetracker/github/`, `jira/`, `linear/`, `supabase/` — only Notion for MVP
- `adapters/eventchannel/supabase/` — events are notify-only, no channel impl needed yet
- `core/application/services/auth/` — auth handled by Supabase directly
- `core/application/services/orchestration/` — no orchestration layer in MVP
- `core/application/workers/jobworker.go`, `syncworker.go` — client is the worker, no server-side workers

### Client
- `core/application/services/engine/hatsu1101/` — not migrated
- `core/application/services/engine/muttsu1101/` — not migrated
- `core/application/services/tools/brave/`, `duckduckgo/`, `mcpbeta/`, `multirepo/`, `platform/web/` — not needed for MVP
- `core/application/services/orchestration/` — no orchestration layer in client MVP
- `core/application/services/compactation/` — compaction handled inside context manager
- `core/application/workers/eventworker.go` — no event-driven work in MVP
- `adapters/eventchannel/supabase/` — events are Phase 5, lightweight
- `adapters/cli/platform/` — presentation is `presentation/naoki/`, not this adapter

### Shared
- `events/` — event types deferred until event channel is real
- `contracts/apiservice/issue.go`, `project.go` — only llm.go and job.go needed for MVP
