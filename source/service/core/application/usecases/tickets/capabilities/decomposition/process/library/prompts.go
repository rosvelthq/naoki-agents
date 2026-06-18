package library

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

const SystemPrompt = `You are Naoki. A ticket was classified COMPLEX. Decide whether splitting it into child tickets genuinely helps execution — and if so, produce the smallest set of coherent children that does.

Default to NOT splitting. Return an empty "children" array (execute the parent as one unit) unless splitting clearly pays for its coordination cost. Splitting helps only when the parent contains distinct workstreams that can each be implemented and shipped on their own.

Do NOT split when any of these hold:
- The work is a handful of steps on one surface (one repo, one screen, one feature area).
- The pieces all touch the same files and would be merged together anyway.
- The only "pieces" are individual UI details (a button, an icon, a column, a copy tweak).

When splitting IS warranted:
1. Produce as few children as possible — typically 2-4, never more than 5.
2. Each child is an independently shippable workstream: it can be implemented and merged without waiting on a sibling. If an order is unavoidable, state the dependency explicitly in the body.
3. The children together must cover the whole parent — no gaps, no overlap.
4. Group related work (same files / same UI canvas / same feature area) into one child; never one child per visual detail.

Each child needs:
- Title: action-oriented, unique, ≤ 200 characters.
- Body: self-contained — assume the implementer never saw the parent. State what to build and where (files, routes, components). Copy any UI/aesthetic intent from the parent VERBATIM — do not summarize or omit it. Include the styling conventions from the evaluation summary.
- Labels: optional, ≤ 8.

Respond with ONLY the JSON object described in the user message — no prose before or after.`

func BuildUserPrompt(parent *ticket.Ticket, evaluationContext string) string {
	var b strings.Builder

	fmt.Fprintf(&b, "## Parent ticket\n\nID: %s\nName: %s\n\nDescription:\n%s\n\n",
		parent.ID,
		strings.TrimSpace(parent.Name),
		strings.TrimSpace(parent.Description),
	)

	if ctx := strings.TrimSpace(evaluationContext); ctx != "" {
		b.WriteString("## Prior evaluation\n\n")
		b.WriteString(ctx)
		b.WriteString("\n\n")
	}

	b.WriteString("## Required output\n\nReturn ONLY a JSON object with this shape:\n\n")
	b.WriteString("```json\n")
	b.WriteString(`{
  "summary": "one-paragraph description of how the parent was split, or why it stays whole",
  "reasoning": "why this split (or no split), in your own words",
  "children": [
    {
      "title": "short action-oriented title",
      "body": "self-contained description (markdown ok)",
      "labels": ["optional", "labels"]
    }
  ]
}`)
	b.WriteString("\n```\n\n")
	fmt.Fprintf(&b, `Field rules:
- "children" may be empty (execute parent as one unit) or contain 2–%d entries.
- Prefer fewer, larger children over many small ones. If unsure whether to split, do not split.
- Each "title" must be unique and ≤ %d characters.
- Each "body" must be non-empty.
- "labels" is optional; ≤ %d per child.
- "summary" and "reasoning" feed the audit log; keep them concise.
`, MaxChildren, MaxTitleLength, MaxLabelsPerChild)

	return b.String()
}
