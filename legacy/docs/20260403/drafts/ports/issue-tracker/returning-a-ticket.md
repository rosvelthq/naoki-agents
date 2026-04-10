# What are the requirements for returning a ticket?

Returning a ticket means naoki stops working and gives control back to a human. This is not a failure — it's a signal that the issue needs something naoki can't provide: judgment, information, access, or a decision.

Every return must include a **reason** and **context** posted as a comment on the issue, so the human knows exactly what happened and what's needed to unblock.

---

## Return Triggers

### 1. Stagnation

Naoki detects that it's not making progress and has exhausted its recovery strategies.

**Patterns that signal stagnation:**

| Pattern | Signal | What it looks like |
|---------|--------|--------------------|
| **Spinning** | Same error signature appears 2+ consecutive iterations | Fix attempt doesn't change the outcome |
| **Oscillation** | Fixing A breaks B, fixing B breaks A | Two problems are coupled and the agent can't solve both |
| **No progress** | Same failure count and type across 2 cycles | Nothing is improving |
| **Diminishing returns** | Progress slowed and plateaued | Went from 5 failures to 4, stuck at 4 |

**Recovery strategies (attempted in order before returning):**

1. **Simplify** — remove complexity, try a more direct approach
2. **Alternative approach** — try a fundamentally different implementation strategy
3. **Root cause analysis** — stop fixing symptoms, step back and analyze
4. **Scope reduction** — deliver what passes, mark the rest as TODO with clear comments

If all four strategies are exhausted and the issue still doesn't pass → return.

**Comment format:**

> This issue is being returned due to stagnation.
>
> **What was attempted:** [summary of approaches tried]
> **Where it's stuck:** [specific error or conflict]
> **What might unblock it:** [suggestion for the human]

### 2. Missing Critical Information

Naoki asked for clarification, waited the maximum number of rounds, and still can't proceed — even with assumptions.

This is different from the "proceed with assumptions" path described in [Readiness & Complexity](./readiness-and-complexity.md). That path is for MEDIUM confidence issues where assumptions are reasonable. This trigger fires when:

- Confidence is LOW (below 50) and stayed there across sync cycles
- The missing information is structural — can't infer a reasonable default (e.g., "which database should this write to?" or "what's the expected behavior when X fails?")
- Proceeding with a wrong assumption would cause damage or significant rework

**Comment format:**

> This issue needs more information before work can start.
>
> **What's missing:** [specific questions, not vague requests]
> **Why it matters:** [what goes wrong if naoki guesses]

### 3. Architectural Ambiguity

The issue requires a decision that has wide-reaching consequences and no obvious right answer.

Examples:
- "Should we use event sourcing or CRUD for this new module?"
- "This requires changing the public API — is that acceptable?"
- "The requested behavior conflicts with [existing behavior X] — which takes priority?"

These are **product or team decisions**, not engineering puzzles. Naoki should not make them.

**Comment format:**

> This issue requires a design decision before implementation.
>
> **The decision:** [what needs to be decided]
> **Options considered:** [brief list with trade-offs]
> **Recommendation:** [optional — naoki can suggest, but the human decides]

### 4. Access or Permission Barriers

Naoki can't complete the work because it lacks access to something required:

- A service, API, or secret it doesn't have credentials for
- A repository or module it can't read/write
- An external system it can't reach (firewall, VPN, auth)

**Comment format:**

> This issue requires access that the agent doesn't have.
>
> **What's needed:** [specific resource or permission]
> **Why:** [what part of the task requires it]

### 5. Divergent Review

During the verification phase, the same issues are flagged across 2 consecutive review cycles and the agent can't resolve them. This means the review criteria and the implementation are in conflict in a way the agent can't reconcile.

**Comment format:**

> Implementation and review criteria are in conflict.
>
> **Flagged issues:** [what keeps failing review]
> **Attempts to resolve:** [what was tried]
> **Possible cause:** [why the agent thinks they conflict]

---

## Return Rules

1. **Always post a comment before returning.** The human should never see a returned ticket with no explanation. The comment is the most important part of the return.

2. **Be specific.** "This is too hard" is not a valid return reason. Every return must name what's blocking and what would unblock it.

3. **Include context, not just the problem.** The human wasn't watching the agent work. The comment should give enough context to understand the situation without digging through logs.

4. **Don't return prematurely.** Exhaust recovery strategies before returning. A return is a last resort, not a first reaction to difficulty.

5. **Don't return silently.** If a job crashes, the system must still post a comment (or queue one for retry). A ticket stuck in "in progress" with no activity and no comment is the worst outcome.

6. **Tag or label the return reason** using whatever mechanism the platform supports. This lets humans filter and triage returned tickets by category (stagnation, missing info, needs decision, access, review conflict).

7. **Preserve work done so far.** If there's a partial implementation on a branch, mention the branch name in the comment. Don't delete partial work — the human may want to continue from there or reference it.

8. **Update the context block.** Set `status: returned` and ensure the branch, PR, phase, and attempt number are current. The context block is the human's quickest way to understand where things stand (see [Context Block](./readiness-and-complexity.md#context-block)).

---

## What Happens After a Return

A returned ticket goes back to human control. Naoki does not re-process it unless:

1. The issue has **changed** since the return (see [Change Detection](./change-detection.md))
2. The change is **relevant** to the return reason — a new comment answering the clarification question, a description update addressing the missing info, or a label indicating "ready to retry"

If a human simply re-assigns the issue to naoki without changing anything, naoki should re-evaluate but will likely return again for the same reason. The system tracks return history to avoid infinite loops.
