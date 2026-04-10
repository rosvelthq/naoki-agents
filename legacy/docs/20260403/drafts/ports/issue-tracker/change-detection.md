# How can a change in a ticket be detected?

Change detection is what makes naoki responsive. Without it, the agent either ignores human feedback or re-processes everything blindly. The goal is to detect **meaningful** changes — ones that affect whether or how naoki should work on the issue.

---

## Why Change Detection Matters

Change detection is used in three scenarios:

1. **Re-queuing returned issues** — A ticket was returned to the human. They responded. Naoki needs to know so it can re-evaluate.
2. **Detecting mid-flight updates** — A ticket is being worked on, but the human updated the description or posted a comment. Naoki may need to adjust.
3. **Avoiding redundant work** — A sync cycle fetches issues naoki already processed. It needs to know if anything changed or if it should skip them.

---

## Change Signals

Not all changes are equal. The adapter must expose change detection, but the application layer decides what's **meaningful** based on context.

### High-Signal Changes (likely require action)

| Signal | What it means | How to detect |
|--------|--------------|---------------|
| **New human comment** | Someone responded — possibly answering a question, giving feedback, or adding context | Compare comment count or latest comment timestamp. Ignore bot/agent comments. |
| **Description updated** | The scope or requirements changed | Compare a hash or timestamp of the description field. |
| **Status changed by human** | The human moved the ticket (e.g., back to "To Do" from "Done", or to "In Progress" manually) | Compare status at last check vs. current status, filtered to transitions the agent didn't make. |
| **New attachments** | Mockups, screenshots, Figma links, or reference materials were added | Compare attachment count or list. |
| **Assignee changed** | The ticket was reassigned — either to a different agent, back to the same agent, or to a human | Compare assignee field. |

### Low-Signal Changes (usually ignorable)

| Signal | Why it's low-signal |
|--------|-------------------|
| **Priority changed** | Affects ordering, not processability. The sync loop already sorts by urgency. |
| **Labels/tags changed** | May be meaningful (e.g., removing a blocker label) but requires context to interpret. Adapters should expose label changes; the application layer decides relevance. |
| **Due date changed** | Like priority — affects urgency scoring, not whether the issue needs re-evaluation. |
| **Sprint/milestone changed** | Organizational metadata, not content. |

### Platform-Specific Signals

Some trackers expose richer change data. Adapters should surface what's available:

- **Jira**: `changelog` API gives field-level diffs with timestamps and actors
- **Notion**: `last_edited_time` on pages, but no field-level diff — must compare snapshots
- **Linear**: webhook events with `updatedFrom` showing previous values
- **GitHub Issues**: timeline events with actor and action type

The port should not require any of these — but adapters that can provide finer-grained signals should do so.

---

## Detection Strategies

The adapter chooses the best strategy based on what the platform supports. The port interface only asks: **"has this issue changed since time T?"** — the adapter decides how to answer.

### Strategy 1: Timestamp Comparison

The simplest approach. Compare the issue's `last_updated_at` (or equivalent) against a stored checkpoint.

- **Pros**: Works on every platform. Cheap. Single API call.
- **Cons**: Can't distinguish meaningful changes from noise (a label change and a description rewrite look the same). False positives on bot-triggered updates.

**When to use**: As the baseline. Every adapter should support at least this.

### Strategy 2: Field-Level Comparison

Store a snapshot of key fields (description hash, status, comment count, attachment count) and compare against current values.

- **Pros**: Can distinguish what changed. Ignores irrelevant updates.
- **Cons**: Requires storing per-issue state. More API calls to fetch full issue data.

**When to use**: When the platform doesn't provide changelogs but you need to filter out noise.

### Strategy 3: Changelog / Event Stream

Some platforms provide a log of what changed, when, and by whom (Jira changelog, GitHub timeline, Linear webhooks).

- **Pros**: Most precise. Can filter by actor (ignore bot changes), by field (only care about description + comments), and by time range.
- **Cons**: Platform-specific. Not universally available.

**When to use**: When available and the volume of changes is high enough that timestamp-only detection causes too many false positives.

---

## Filtering: What Counts as "Changed"

Raw change detection produces signals. The application layer filters them for relevance based on the issue's current state:

### If the issue was returned

A change is relevant if it addresses the return reason:

| Return Reason | Relevant Change |
|---------------|----------------|
| Missing information | New human comment, description update |
| Needs design decision | New human comment with decision |
| Stagnation | New comment with guidance, description narrowed |
| Access barrier | New comment confirming access granted |
| Review conflict | New comment resolving the conflict |

Irrelevant changes (priority bump, label change, sprint move) should **not** trigger re-processing of a returned issue.

### If the issue is in progress

A change is relevant if it affects the current work:

- **Description updated** → may need to pause and re-read requirements
- **New human comment** → may contain feedback or a course correction
- **Status changed by human** → may signal cancellation or deprioritization
- **Assignee changed away from agent** → stop work immediately

### If the issue was completed

A change is relevant if it signals reopening:

- **Status moved back to a processable state** (e.g., "To Do") → treat as a new issue, but check for prior work (branches, PRs)
- **New comment from QA** after the PR was merged → possible regression, treat as reopened

---

## Bot Comment Filtering

A critical detail: the agent's own comments and status changes must **not** trigger re-processing. Every adapter must be able to distinguish:

- Comments authored by the agent vs. comments authored by humans
- Status transitions made by the agent vs. transitions made by humans

How this is implemented depends on the platform:

- **Author field**: Most trackers include an author on comments and changelog entries. The adapter filters by the agent's identity.
- **Marker prefix**: If the platform doesn't expose author reliably, the agent can prefix its comments with a known marker (e.g., `[naoki]`) and filter on read.
- **Bot flag**: Some platforms have a bot/automation flag on users or comments.

---

## Sync Cadence and Polling

Change detection runs on every sync cycle. The sync interval is configurable but should balance responsiveness with API rate limits:

- **Too fast** (< 1 min): Wastes API quota, gains little since humans don't respond that quickly
- **Too slow** (> 30 min): Delays response to human feedback, makes the agent feel unresponsive
- **Recommended default**: 5 minutes for active work, configurable per deployment

Adapters that support webhooks or push notifications can bypass polling entirely, but the port must work without them (polling is the universal fallback).
