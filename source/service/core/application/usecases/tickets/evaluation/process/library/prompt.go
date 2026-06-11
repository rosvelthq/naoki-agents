package library

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/ticket"
)

// BuildUserPrompt assembles the human-side LLM message: ticket context,
// repo inventories, and the required JSON output shape.
func BuildUserPrompt(
	primary *ticket.Ticket,
	invs []RepoInventory,
	expectedTickets []string,
) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Ticket\n\nID: %s\nName: %s\n\nDescription:\n%s\n\n",
		primary.ID, strings.TrimSpace(primary.Name), strings.TrimSpace(primary.Description))

	fmt.Fprintf(&b, "## Repositories (%d)\n\n", len(invs))
	for _, inv := range invs {
		fmt.Fprintf(&b, "### %s (default branch: %s)\n\n%s\n\n",
			inv.Repo.Key(), inv.Repo.DefaultBranch, strings.TrimSpace(inv.Inventory))
	}

	fmt.Fprintf(&b, "## Required output\n\nReturn ONLY a JSON object with this shape:\n\n")
	b.WriteString("```json\n{\n  \"tickets\": [\n")
	for i, id := range expectedTickets {
		fmt.Fprintf(&b, "    {\n      \"ticket_id\": %q,\n      \"complexity\": \"SIMPLE|STANDARD|COMPLEX\",\n      \"confidence\": 0,\n      \"summary\": \"3-5 sentence plan\",\n      \"reasoning\": \"why this verdict\"\n    }", id)
		if i < len(expectedTickets)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  ]\n}\n```\n\n")
	b.WriteString(`Field rules:
- "complexity" reflects the work the entire job (all repos together) requires; pick exactly one of SIMPLE, STANDARD, COMPLEX.
- "confidence" is 0..100; below 60 signals you would prefer to ask questions before proceeding.
- "summary" feeds the downstream execution job — it MUST be concrete and include:
    (a) whether the ticket is UI/frontend, backend/API, or both,
    (b) scope and order of operations,
    (c) files or areas to touch.
`)
	return b.String()
}

// SystemPrompt frames the evaluation task for the shared agent loop.
const SystemPrompt = `You are Naoki, an agent evaluating a code repository.
Given the ticket and the repositories listed below, decide:
1. The complexity tier the work requires (SIMPLE, STANDARD, or COMPLEX).
2. Your confidence (0..100) that you understand the request well enough
   to proceed without further clarification.
3. A concrete plan summary that a downstream implementation agent can act on.
   State explicitly whether the ticket is UI/frontend, backend/API, or both.
   Include order of operations and files or areas to touch.
When ready, call submit_evaluation with the exact JSON shape requested by the user message.
Do not answer with plain text.`
