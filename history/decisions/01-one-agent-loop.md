# 01. One loop instead of fixed phases

- **Status:** adopted.
- **Period:** March to May 2026

## Context

The first engine, `muttsu1`, took every request through six phases: ingestion, exploration, synthesis, planning, implementation and verification. Each had its own instructions and limits. It could go back from verification to planning, but only as an exception.

That caused two problems. The later phases often needed something from an earlier one, and a simple question went through the same steps as a large change.

## Decision

Run the agent as a single open loop, `hatsu1`. The model chooses the next step, calls tools when it needs them and says when it is done.

The second version, `hatsu2`, added the safeguards an open loop needs:

- parallel execution when every call is read-only;
- detection of calls that repeat or make no progress;
- exponential backoff for transient model errors, and a limit on repeated failures of the same tool with the same arguments;
- context compaction based on the limits of the model.

## Alternatives

- **Keep the six phases in a fixed sequence.** Discarded because of the two problems above.
- **Let the agent move freely between the phases.** We never built it. Looking back, the phases would have made sense if the agent could move freely between them.

## Consequences

- The same loop later served the assistant, the sessions and the tickets.
- Control moved from structure to limits: budgets, compaction and stall detection.
- During the transition the engine could be chosen at startup, and `muttsu1` was still the default. The service that came next kept only one, `hatsu`, adapted from `hatsu2`.
