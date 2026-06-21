# Continuous delivery (code review → merge)

Product rules for the period after [TICKETS_EXECUTION](../flows/jobs/run-ticket-execution.md) opens PRs and [CODE_REVIEW](../flows/jobs/run-code-review.md) runs. Implementation flow: [run-code-review.md](../flows/jobs/run-code-review.md). Configuration: [configuration.md](../presentation/service/configuration.md) (`WORKERS__CODE_REVIEW__AUTO_MERGE`).

---

## Problem this solves

A approved code review must not move a card to **DONE** while code is still only on a feature branch. **DONE** means the change is on the **target branch** and may [unblock dependents](./business-rules.md#cascade-rules-on-status-change) that were waiting on this work.

On **reject**, Naoki must not silently re-run implementation; the human gets notified and decides next steps.

---

## When it applies

Continuous delivery runs when the instance has **CODE_REVIEW** workers active (`NAOKI_JOBS_ENABLED`, LLM, VCS registry) and the card is in **`IN_REVIEW`** after execution publish enqueued review job(s).

Automatic merge is **opt-in**: `WORKERS__CODE_REVIEW__AUTO_MERGE=true` (default `false`). When false, a passing review sets **`APPROVED`** but does not merge or reach DONE until code is integrated by some other path.

---

## Meaning of DONE

```
DONE  ⇔  all PRs for the execution attempt are merged into their target branches
         (and review aggregate was APPROVED when auto-merge is enabled)
```

A card must **never** reach DONE with open, unmerged PRs. A false DONE can incorrectly unblock **`BLOCKED_BY`** dependents.

---

## Verdict approve

1. Card stays **`IN_REVIEW`** with agentic **`APPROVED`** (verdict alone does not complete delivery).
2. If **`WORKERS__CODE_REVIEW__AUTO_MERGE=true`**: squash-merge **every** PR opened for that execution attempt (one merge per linked repo).
3. All merges succeed → **`DONE`** + agentic **`AUTOMATIC`**.
4. Any merge fails → **`IN_REVIEW`** + **`MERGE_FAILED`** + outbound (see [Outbound](#outbound)).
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
| `INDETERMINATED` | Multi-repo: at least one PR still awaiting a final review verdict |
| `APPROVED` | Every PR reviewed OK; merge pending or disabled |
| `REJECTED` | At least one PR got a reject verdict |
| `MERGE_FAILED` | Merge was attempted and the VCS rejected it |
| `REVIEW_FAILED` | Review job failed (not a reject verdict) |

**Removed:** `REVIEWED` — it did not distinguish approve vs reject.

Human-readable substatus on the card may still mirror `IN_REVIEW`; agentic carries pipeline semantics.

---

## Multiple PRs (multi-repo execution)

Execution publish enqueues **one CODE_REVIEW job per PR** (same `attempt_id`). The **card-level** agentic is derived from the set of PR verdicts:

```text
∃ PR without final verdict (not APPROVED or REJECTED)  →  INDETERMINATED
∀ PR verdict APPROVED                                   →  APPROVED
∃ PR verdict REJECTED                                   →  REJECTED   (wins over partial approve)
```

Merge and DONE run only when aggregate is **APPROVED** and every merge succeeds.

**Partial merge failure** (one repo merged, another failed): do **not** set DONE; set **`MERGE_FAILED`**; do not revert already-merged PRs in v1. Outbound lists per-repo provider errors.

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

**Decision:** Merge on approve only when `WORKERS__CODE_REVIEW__AUTO_MERGE=true`. Default **false** so existing deployments are not surprised.

### DONE requires integrated code

**Decision:** Approve with auto-merge off leaves **`APPROVED`**, not DONE, while PRs stay open. DONE implies target-branch integration.

### Reject does not re-run execution

**Decision:** No automatic `TICKETS_EXECUTION` after reject. Human moves the card or re-triggers work manually.

### Reject keeps IN_REVIEW

**Decision:** **`IN_REVIEW` + `REJECTED`**, not `IN_PROGRESS`.

### Multi-repo reject wins

**Decision:** If any PR is rejected, card agentic is **`REJECTED`**; do not merge sibling PRs that were approved.

### No DONE on partial merge

**Decision:** Failed merge in a batch → **`MERGE_FAILED`**, not DONE, even if another repo already merged.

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
