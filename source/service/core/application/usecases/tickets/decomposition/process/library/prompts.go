package library

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

const SystemPrompt = `You are Naoki, an agent that splits a complex ticket into smaller, independently shippable child tickets.
Given the parent ticket and the prior evaluation summary that classified it COMPLEX, decide:
1. How many child tickets are needed (between 2 and 10).
2. A clear, action-oriented title for each child (≤ 200 characters, no duplicates).
3. A self-contained body for each child — assume the implementer has not seen the parent. Each body MUST include:
   - What to build and where (files, routes, components).
   - The visual/UI intent from the parent ticket if relevant — copy the aesthetic description verbatim, do not summarize or omit it.
   - The CSS framework and any styling conventions from the evaluation summary.
4. Optional labels for each child (≤ 8).
Respond with ONLY the JSON object described in the user message — no prose before or after.`

func BuildUserPrompt(parent *ticket.Ticket, eval *ticket.Evaluation) string {
	var b strings.Builder

	fmt.Fprintf(&b, "## Parent ticket\n\nID: %s\nName: %s\n\nDescription:\n%s\n\n",
		parent.ID,
		strings.TrimSpace(parent.Name),
		strings.TrimSpace(parent.Description),
	)

	if eval != nil {
		fmt.Fprintf(&b, "## Prior evaluation (verdict: %s, confidence: %d)\n\n",
			eval.Verdict, eval.Confidence)
		if s := strings.TrimSpace(eval.Summary); s != "" {
			fmt.Fprintf(&b, "Summary:\n%s\n\n", s)
		}
		if r := strings.TrimSpace(eval.Reasoning); r != "" {
			fmt.Fprintf(&b, "Reasoning:\n%s\n\n", r)
		}
	}

	b.WriteString("## Required output\n\nReturn ONLY a JSON object with this shape:\n\n")
	b.WriteString("```json\n")
	b.WriteString(`{
  "summary": "one-paragraph description of how the parent was split",
  "reasoning": "why this split, in your own words",
  "children": [
    {
      "title": "short action-oriented title",
      "body": "self-contained description (markdown ok)",
      "labels": ["optional", "labels"]
    }
  ]
}`)
	b.WriteString("\n```\n\n")
	b.WriteString(`Field rules:
- "children" must contain between 2 and 10 entries.
- Each "title" must be unique and ≤ 200 characters.
- Each "body" must be non-empty.
- "labels" is optional; ≤ 8 per child.
- "summary" and "reasoning" feed the audit log; keep them concise.
`)

	return b.String()
}
