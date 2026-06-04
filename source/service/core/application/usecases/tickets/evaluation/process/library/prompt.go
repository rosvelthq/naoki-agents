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
    (a) whether the ticket is frontend/UI, backend, or both,
    (b) scope and order of operations,
    (c) if UI: the styling solution detected in the repo — be specific (e.g. "Tailwind v3", "PostCSS + CSS Modules", "styled-components", "plain CSS") — never assume Tailwind if evidence points elsewhere,
    (d) the exact visual/UI intent from the ticket if one exists — quote it, never paraphrase or omit it,
    (e) if UI: any gaps in the styling toolchain that must be fixed before implementing (skip if not a UI ticket).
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
   First, determine whether the ticket is frontend/UI work, backend/API work, or both — state it explicitly.
   The summary MUST also include:
   - The order of operations and files to touch.
   - If the ticket is UI work: the styling solution the project uses (Tailwind, PostCSS, CSS Modules, styled-components, plain CSS, etc.) as identified from package.json or config files. State "unknown" if not determinable from the repo inventory.
   - The visual/UI intent from the ticket verbatim if the ticket describes a specific aesthetic, concept, era, or design style — do not paraphrase or omit it. The execution agent must know exactly what the user wants to see.
   - Any gaps in the styling toolchain that the execution agent should fix before implementing UI (missing config, broken imports, etc.). Skip this if the ticket is not UI work.
When ready, call submit_evaluation with the exact JSON shape requested by the user message.
Do not answer with plain text.`
