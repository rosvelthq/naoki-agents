# What should be done when an issue is very complex?

Before naoki starts working on an issue, it must answer two questions:

1. **Is this issue ready?** — Does it have enough information to start?
2. **How complex is it?** — What level of effort and intelligence does it require?

These are separate concerns. A simple issue can be unready (missing acceptance criteria). A complex issue can be perfectly ready (well-scoped architecture change with clear requirements).

---

## Issue Readiness

### Minimum Requirements

An issue is **not processable** unless it has:

- A title
- A description (or body) with enough context to understand what's being asked
- An assignee matching the agent

These are hard gates. If any is missing, the issue is skipped silently — no comment, no status change. The sync loop will pick it up again when the missing data appears.

### Readiness Evaluation (Confidence Score)

Beyond minimum requirements, naoki evaluates how **ready** an issue is to be worked on. This produces a confidence score from 0 to 100.

| Factor | Weight | High Score | Low Score |
|--------|--------|------------|-----------|
| **Clear intent** | 25% | The objective is unambiguous | Can't tell what's being asked |
| **Bounded scope** | 20% | Single focused change | Unbounded or epic-sized |
| **Testable outcome** | 20% | Clear way to verify success | No way to know if it's done |
| **Technical clarity** | 20% | Know where and how to change | No idea where to start |
| **Supporting materials** | 15% | Has mockups, examples, references | Major UI work with no visual guidance |

### Confidence Tiers

| Score | Tier | Action |
|-------|------|--------|
| **80–100** | HIGH | Proceed immediately. If optional fields are missing (acceptance criteria, test plan), infer and enrich them. |
| **50–79** | MEDIUM | Post 2–3 specific clarification questions. Wait for response on next sync cycle. After 3 unanswered rounds, proceed with documented assumptions. |
| **0–49** | LOW | Post a comment explaining what's missing and why work can't start. Skip the issue. Re-evaluate on every sync cycle in case it gets updated. |

### Clarification Questions

When posting clarification questions (MEDIUM confidence), the rules are:

- **Be specific, not vague.** "Should the delete button appear in the row actions or the page header?" — not "Can you clarify the UI?"
- **Offer options when possible.** "Option A: add validation at the API layer. Option B: add it at the form level. Which do you prefer?" — gives the human a fast path to answer.
- **Maximum 3 questions per round.** More than that signals the issue itself needs rewriting, not clarifying.
- **Never repeat a question.** Track what's been asked (via comment history) and don't ask again.
- **Label or tag the issue** to signal it's waiting for human input (adapter maps this to whatever the platform supports — labels, tags, custom fields, status).

### Proceeding with Assumptions

After 3 sync cycles with no human response to clarification:

1. Remove the "needs clarification" signal
2. Add a "proceeding with assumptions" signal
3. Post a comment listing each assumption being made, with a brief rationale
4. Begin work

This prevents issues from rotting in a "waiting" state forever. The human can always course-correct during review.

---

## Issue Complexity

Complexity determines **how naoki works**, not **whether** it works. It drives model selection, iteration budgets, and escalation thresholds.

### Complexity Tiers

| Metric | SIMPLE | STANDARD | COMPLEX |
|--------|--------|----------|---------|
| Files likely affected | 1–3 | 4–8 | 9+ |
| Cross-cutting concerns | None | 1–2 modules | 3+ modules |
| New patterns required | None | Minor adaptation | New architecture or patterns |
| External integrations | None | Existing APIs | New third-party systems |
| Estimated scope | Small fix or feature | Feature with multiple touchpoints | Architectural change or large feature |

### What Complexity Controls

- **Model tier** — Simple issues use lighter/cheaper models. Complex issues use the most capable models. The pipeline's model resolution uses complexity as input.
- **Iteration budget** — Simple issues get fewer tool-call loops and review cycles. Complex issues get more room to explore and iterate.
- **Escalation threshold** — Simple issues escalate to human faster (fewer retries before giving up). Complex issues are given more patience.
- **Scope reduction** — When a complex issue stalls, naoki can propose delivering a subset and splitting the rest into follow-up issues.

### Dynamic Escalation

Complexity is assessed initially but can **escalate during execution**:

- If a SIMPLE issue fails after exhausting its iteration budget → re-classify as STANDARD and retry with more resources
- If STANDARD fails → re-classify as COMPLEX
- If COMPLEX fails → escalate to human (see [Returning a Ticket](./returning-a-ticket.md))

Complexity never de-escalates mid-execution. Once promoted, it stays at the higher tier for the remainder of the job.

---

## Handling Truly Large Issues

Some issues are too large for a single agent run, regardless of complexity tier. Signals:

- Description reads like an epic or initiative, not a task
- Multiple unrelated deliverables bundled together
- Requires sequential phases where each depends on human feedback (design review → implementation → integration test → deployment)

When naoki detects an oversized issue, it **decomposes it into sub-tasks** and creates them in the tracker:

### Decomposition Process

1. **Analyze the issue** — identify the independent deliverables, their dependencies, and a logical ordering
2. **Create sub-tasks** in the tracker, each with:
   - A clear, scoped title
   - A description referencing the relevant slice of the parent issue
   - A reference to the parent issue (parent link, relation, or mention — whatever the platform supports)
   - The same assignee as the parent issue (naoki)
3. **Update the parent issue** with a comment listing the created sub-tasks and explaining the breakdown rationale
4. **Mark the parent issue as decomposed** — using a label, tag, or status that signals "this issue has been split, work happens on the children"
5. **Begin working on the sub-tasks** in dependency order, one at a time

### Sub-Task Rules

- Each sub-task must be **independently deliverable** — it should produce a working PR that can be reviewed and merged on its own
- Sub-tasks should be **ordered by dependency** — if task B depends on task A's branch, task A goes first
- Each sub-task gets its own branch, PR, and [context block](#context-block)
- The parent issue's context block tracks the overall decomposition state: which sub-tasks exist, which are done, which are in progress
- When **all sub-tasks are completed**, naoki transitions the parent issue to done and posts a summary comment

### When Not to Decompose

Naoki does **not** decompose when:

- The issue is complex but **single-scoped** — a hard problem is not the same as a big problem. A tricky algorithm change touching 15 files is COMPLEX, not oversized.
- The sub-tasks would be **trivially small** (one-line changes) — decomposition overhead isn't worth it
- The issue explicitly says "do not split" or the human has already defined the scope as intentionally large

In those cases, treat it as COMPLEX and work within the escalation/return flow.

---

## Context Block

Every issue naoki works on gets a **context block** — a structured section maintained by the agent in the issue tracker. This is naoki's working memory for the issue, visible to humans, and persisted across sync cycles.

The context block lives as a **comment or a designated field** on the issue (adapter chooses the best mechanism for the platform). It is updated as work progresses.

### What the Context Block Contains

```
[naoki:context]
status: in_progress
complexity: STANDARD
confidence: 82
branch: feat/add-user-auth
pr: https://github.com/org/repo/pull/142
phase: implementation
attempt: 1
sub-tasks:
  - GE-201: done
  - GE-202: in_progress
  - GE-203: pending
assumptions:
  - Using bcrypt for password hashing (no preference stated)
last-updated: 2026-03-21T14:30:00Z
[/naoki:context]
```

### Fields

| Field | Description | When updated |
|-------|-------------|--------------|
| `status` | Agent's internal status for this issue (evaluating, waiting_clarification, in_progress, returned, done) | On every state transition |
| `complexity` | Current complexity tier (SIMPLE, STANDARD, COMPLEX) | On initial evaluation and on escalation |
| `confidence` | Readiness confidence score (0–100) | On initial evaluation and re-evaluation |
| `branch` | Git branch name created for this issue | When work begins |
| `pr` | Pull request URL | When PR is created |
| `phase` | Current pipeline phase (ingestion, exploration, synthesis, planning, implementation, verification) | On phase transitions |
| `attempt` | Which attempt this is (increments on retry after return) | On each new attempt |
| `sub-tasks` | List of child issues with their status (only for decomposed issues) | When sub-tasks are created or their status changes |
| `assumptions` | Assumptions made when proceeding without clarification | When proceeding with assumptions |
| `last-updated` | Timestamp of last context block update | On every update |

### Rules

1. **One context block per issue.** Updated in place, never duplicated. The adapter must find and replace the existing block, not append a new one.
2. **Machine-readable, human-scannable.** The format uses simple key-value pairs. A human glancing at it should immediately understand where things stand.
3. **The context block is not a log.** It reflects current state, not history. For history, use comments. The context block answers "where are we now?", comments answer "what happened?".
4. **Delimited with markers.** The `[naoki:context]` / `[/naoki:context]` markers let the adapter find and parse the block reliably, even in platforms that store it as free-text (comments, description append).
5. **Survives returns.** When an issue is returned and later re-queued, the context block from the previous attempt is preserved. The `attempt` counter increments, but branch/PR/assumptions from prior attempts remain visible.
6. **Adapter decides placement.** Some platforms support structured custom fields (ideal). Others need it as a pinned comment or an appended section in the description. The port doesn't dictate where — only that it exists and is kept current.
