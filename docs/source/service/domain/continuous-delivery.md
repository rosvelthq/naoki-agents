# Continuous delivery (code review → merge)

Product rules for the period after [TICKETS_EXECUTION](../flows/jobs/run-ticket-execution.md) opens PRs and [CODE_REVIEW](../flows/jobs/run-code-review.md) runs. Implementation flow: [run-code-review.md](../flows/jobs/run-code-review.md). Configuration: [configuration.md](../presentation/service/configuration.md) (`PRESENTATION__WORKERS__CODE_REVIEW__AUTO_MERGE`).

---

## Problem this solves

An approved code review can merge its PR into the target branch and move the card to **DONE**. This may [unblock dependents](./business-rules.md#cascade-rules-on-status-change).

On **reject**, Naoki must not silently re-run implementation; the human gets notified and decides next steps.

---

## When it applies

Continuous delivery runs when the instance has **CODE_REVIEW** workers active (`INTERNAL__JOBS__ENABLED`, LLM, VCS registry) and the card is in **`IN_REVIEW`** after execution publish enqueued review job(s).

Automatic merge is **opt-in**: `PRESENTATION__WORKERS__CODE_REVIEW__AUTO_MERGE=true` (default `false`). When false, a passing review leaves the card in **`IN_REVIEW`** with **`APPROVED`**.

---

## Meaning of DONE

With auto-merge enabled, a successful merge can move the ticket to **`DONE`** while other PRs are still open.

---

## Verdict approve

1. Card stays **`IN_REVIEW`** with agentic **`APPROVED`** (verdict alone does not complete delivery).
2. If **`PRESENTATION__WORKERS__CODE_REVIEW__AUTO_MERGE=true`**: squash-merge the PR reviewed by this job.
3. The merge succeeds → **`DONE`** + agentic **`AUTOMATIC`**.
4. The merge fails → **`IN_REVIEW`** + **`MERGE_FAILED`** + outbound (see [Outbound](#outbound)).
5. If auto-merge is off → remain **`APPROVED`** with open PRs until integration happens elsewhere.

---

## Verdict reject

1. **`IN_REVIEW`** + agentic **`REJECTED`**.
2. **No** automatic re-enqueue of `TICKETS_EXECUTION`.
3. Outbound: SYSTEM thread on the card + email.

---

## Review job failure (not a reject verdict)

When the CODE_REVIEW worker fails before a normal verdict (process/apply crash-class path, tool-class terminal failure):

1. **`IN_REVIEW`** + agentic **`REVIEW_FAILED`**.
2. Outbound as above.

This is distinct from **`REJECTED`**, which is a deliberate LLM verdict.

---

## Mergeability

“Can we merge?” is **not** a Naoki RBAC check. It is whether the **VCS accepts the merge** for that PR at that moment: branch protection, required checks still pending, merge conflicts, app missing merge permission, etc.

The provider response from **`MergePR`** (and optionally PR `mergeable` state from **`GetPR`**) is authoritative. Naoki surfaces the error to the user; it does not invent its own permission model.

Merge method in v1: **squash** for all repos.

---

## Agentic values in IN_REVIEW

Enforced in Postgres (`tkt_tickets_agentic_check`) and `core/domain/ticket/agentic.go`.

| Agentic | Meaning |
|---------|---------|
| `QUEUED` | CODE_REVIEW job(s) enqueued |
| `REVIEWING` | Review worker running |
| `INDETERMINATED` | Recognized review state |
| `APPROVED` | The review job approved its PR. Merge is pending or disabled. |
| `REJECTED` | The review job rejected its PR. |
| `MERGE_FAILED` | Merge was attempted and the VCS rejected it |
| `REVIEW_FAILED` | Review job failed (not a reject verdict) |

**Removed:** `REVIEWED` — it did not distinguish approve vs reject.

Human-readable substatus on the card may still mirror `IN_REVIEW`; agentic carries pipeline semantics.

---

## Multiple PRs (multi-repo execution)

Execution publish enqueues **one CODE_REVIEW job per PR** for the same `attempt_id`. Each job applies its verdict to the card and publishes against its own PR. A successful auto-merge can move the card to **`DONE`**. A failed merge records **`MERGE_FAILED`** for that job’s PR.

---

## Outbound

| Situation | Channels |
|-----------|----------|
| Reject verdict | SYSTEM thread + email |
| Merge failed | SYSTEM thread (includes provider errors) + email |
| Review job failed | SYSTEM thread + email |

Email v1 reuses **`TemplateReviewRequested`** for all of the above (no separate templates yet).

Notifier keys: `(IN_REVIEW, REJECTED)`, `(IN_REVIEW, MERGE_FAILED)`, `(IN_REVIEW, REVIEW_FAILED)` — see `services/notifier/ticket/trigger.go`.

---

## Design decisions

Record of product choices for this behavior.

### Auto-merge is opt-in

**Decision:** Merge on approve only when `PRESENTATION__WORKERS__CODE_REVIEW__AUTO_MERGE=true`. The default is `false`.

### DONE after auto-merge

**Decision:** Approve with auto-merge off leaves the card in **`IN_REVIEW`** with **`APPROVED`**.

### Reject does not re-run execution

**Decision:** No automatic `TICKETS_EXECUTION` after reject. Human moves the card or re-triggers work manually.

### Reject keeps IN_REVIEW

**Decision:** **`IN_REVIEW` + `REJECTED`**, not `IN_PROGRESS`.

### Per-PR review verdicts

**Decision:** A reject verdict sets **`REJECTED`**. A separate approved job can still merge its own PR.

### Per-PR merge outcomes

**Decision:** A failed merge sets **`MERGE_FAILED`**. A successful merge from another approved job can move the card to **`DONE`**.

### MERGE_FAILED vs APPROVED

**Decision:** After a failed merge attempt, agentic is **`MERGE_FAILED`**, not generic **`APPROVED`**, so the board shows delivery blocked.

### REVIEW_FAILED vs REJECTED

**Decision:** Job/infrastructure failure → **`REVIEW_FAILED`**. LLM reject verdict → **`REJECTED`**.

### Outbound is thread + email

**Decision:** Both channels on reject and failure paths.

### Email templates

**Decision:** Reuse **`TemplateReviewRequested`** until dedicated copy exists.

### No merge retry loop (v1)

**Decision:** Do not hammer `MergePR` in a tight loop. Waiting for CI and retried delivery are handled in a **later** product increment (see below).

### CI checks (planned)

**Decision:** When CI gating ships, wait for **all required** GitHub checks on the PR — no per-context allowlist in the first version.

---

## Planned: CI gate and dedicated merge job

Not part of the current shipped behavior; agentic values above stay stable when this lands.

1. **Snooze CODE_REVIEW** until required PR checks are green (job not claimed / deferred `claimable_at`).
2. **`CODE_MERGE` job** — lightweight, no LLM: merge all PRs when aggregate is **`APPROVED`**, CI is green, and auto-merge is enabled. Replaces inline merge in the CODE_REVIEW publish path.
3. Retry after **`MERGE_FAILED`** becomes a human-triggered or scheduled **`CODE_MERGE`**, not an automatic execution retry.

Cards may sit in **`IN_REVIEW` / `APPROVED`** while CI runs; that state is the handoff point for the merge job.

---

## Related rules

- [Cascade on DONE](./business-rules.md#cascade-rules-on-status-change) — why false DONE is dangerous.
- [Job apply/publish retry policy](./business-rules.md#job-retries-and-crash-classification) — CODE_REVIEW apply is not retried; publish merge failure sets **`MERGE_FAILED`** via finalize.
- [Execution → CODE_REVIEW enqueue](../flows/jobs/run-ticket-execution.md) — one review job per opened PR.
