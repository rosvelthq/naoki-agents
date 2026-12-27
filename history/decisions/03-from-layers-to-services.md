# 03. From layers to services

- **Status:** partly adopted. Of nine planned pieces, three were extracted.
- **Period:** September and October 2026

## Context

Naoki started with a hexagonal architecture: domain, ports, use cases and adapters, each in its own layer. Several of its rules existed only in documents, and the code broke them.

It also needed decoupling. Naoki changed direction often, and the idea was to move one piece without dragging the rest along. If it made sense later, that piece could run as a separate service. Microservices were not the goal.

Before moving anything there was a test: two coding agents got the same task on an example. Both followed every rule the build checked. The rules that were only written down were broken, at least in part.

## Decision

Group the code by service. Each one owns its data and exposes a small contract; the rest stays in `internal/`, where Go does not let the others in. Everything still runs in the same program.

The migration goes one service at a time, and each step first adds the rule that protects it.

| Piece | What it handles | Outcome |
|---|---|---|
| Ecosystems | Machines, containers and their life cycle | Extracted: [`ecosystem`](../../source/services/ecosystem/) |
| Jobs | Queue, leases and retries | Extracted: [`jobmachine`](../../source/services/jobmachine/) |
| Conversations | Threads and messages | Extracted: [`conversations`](../../source/services/conversations/) |
| Agent Runtime | Loop, tools and limits | There was a first version (#350), closed without merging. The runtime stayed in `source/service` |
| Actions | Automatic steps, such as applying migrations on merge | Not started |
| Work | Projects, tickets and execution | Not started |
| Environments | The preview as part of the product | Not started |
| Usage | Consumption and quotas | Not started |
| Access | Identity, organizations and permissions | Not started |

## Why those three

- **Ecosystems went first** because its contract already half existed and had four implementations with no shared test.
- **Jobs** counted active jobs by joining ticket and project tables. Now each job keeps the keys it needs, and the queue does not know what a ticket is.
- **Conversations** was extracted together with the redesign of the history. That part had to be rewritten anyway, so it was written directly in the new place.

## Discarded alternatives

- **Letting a service read another one's tables.** That is what had tied the queue to the tickets.
- **Migrating everything at once.** The number of services was left open on purpose, to be decided on reaching each one.

## Consequences

- Both structures live side by side: the earlier one in `source/service` and the new one in `source/services`.
- The architecture check rejects imports from `source/service` by packages in the new layout. It also rejects any violation added beyond the baseline.
- [`previewagent`](../../source/services/previewagent/) was not in the plan: it came later and used the new structure from the start.
- The migration stopped in October, when the product became the priority.
