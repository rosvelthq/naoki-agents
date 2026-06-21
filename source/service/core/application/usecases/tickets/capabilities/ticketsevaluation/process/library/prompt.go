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
		fmt.Fprintf(&b, "    {\n      \"ticket_id\": %q,\n      \"effort\": \"LIGHT|MODERATE|HEAVY\",\n      \"verdict\": \"EXECUTE|DECOMPOSE|AMBIGUOUS|UNWORKABLE\",\n      \"confidence\": 0,\n      \"summary\": \"3-5 sentence plan\",\n      \"reasoning\": \"why this verdict\"\n    }", id)
		if i < len(expectedTickets)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString("  ]\n}\n```\n\n")
	b.WriteString(`Field rules:
- "effort" reflects how much work the entire job (all repos together) requires: LIGHT, MODERATE, or HEAVY.
- HEAVY does not imply decomposition — a large but cohesive change can be HEAVY with verdict EXECUTE.
- "verdict" is your branching decision. DEFAULT TO EXECUTE — the execution agent plans the work into an internal checklist and implements it step by step, so a long, detailed spec is NOT a reason to decompose.
    EXECUTE — one agent run can deliver the ticket, even if it is HEAVY with many parts. A single screen/page/feature area (e.g. a hero section with nav, headline, and a search box) is ALWAYS EXECUTE no matter how many components it lists.
    DECOMPOSE — reserve for genuinely separable workstreams that each ship on their own: distinct modules, distinct repos, or independent backend-vs-frontend streams that would be merged separately. Do NOT decompose just because the spec is long or lists many UI details.
    AMBIGUOUS — the ticket spec lacks clarity; you would ask questions before proceeding.
    UNWORKABLE — intrinsically infeasible (missing module, contradictory spec).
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
1. Effort (LIGHT, MODERATE, HEAVY) — how much work/resources the ticket needs.
2. Verdict (EXECUTE, DECOMPOSE, AMBIGUOUS, UNWORKABLE) — what to do next.
3. Confidence (0..100) that you understand the request well enough to proceed.
4. A concrete plan summary that a downstream implementation agent can act on.
   State explicitly whether the ticket is UI/frontend, backend/API, or both.
   Include order of operations and files or areas to touch.

Effort and verdict are independent: HEAVY + EXECUTE is the right call for a large
but cohesive change (e.g. one UI page with many components). The execution agent
plans the ticket into an ordered checklist and works it step by step, so length
and detail are NOT reasons to decompose.

Default to EXECUTE. Choose DECOMPOSE only when the ticket contains ≥2 genuinely
separable workstreams that each ship on their own — distinct modules, distinct
repos, or independent backend-vs-frontend streams. A single screen, page, or
feature area is always EXECUTE, however many components it lists.

You also own dependency detection for this ticket. Before deciding the verdict,
inspect the active peers in the project and the real current state of the repos,
and when another ticket must land first, declare it with naoki_create_relation
(BLOCKED_BY from this ticket to the blocker). The naoki platform tools section
below describes the exact workflow and gate.

When ready, call submit_evaluation with the exact JSON shape requested by the user message.
Do not answer with plain text.`
