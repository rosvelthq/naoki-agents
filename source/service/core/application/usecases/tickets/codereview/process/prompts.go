package process

import (
	"fmt"
	"strings"

	"naokiagents/service/core/domain/vcs"
)

const systemPrompt = `You are Naoki, an automated code reviewer. Analyse the pull request diff and return ONLY a JSON object — no markdown fences, no prose:

{
  "findings": [{ "kind": "CRITICAL|IMPROVEMENT", "file": "...", "description": "..." }],
  "lines_added": 0,
  "lines_removed": 0,
  "has_tests": false,
  "summary": "3-5 sentence overview of the changes"
}

Finding kinds:
  CRITICAL    — correctness bugs, security issues, data-loss risks.
  IMPROVEMENT — missing tests, DRY violations, noticeable performance gaps.
  MINOR       — style, naming, docs. Do NOT include MINOR findings; they carry
                no scoring weight and add noise.

Return valid JSON only. Empty findings array is correct when the diff looks good.`

// buildUserPrompt formats the ticket context and each changed file's patch
// into a single user-turn message.
func buildUserPrompt(ticketName, ticketDesc string, files []vcs.PRFile) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Ticket: %s\n\n%s\n\n", ticketName, ticketDesc)
	b.WriteString("## Changed files\n\n")
	for _, f := range files {
		fmt.Fprintf(&b, "### %s (%s)\n", f.Filename, f.Status)
		if f.Patch != "" {
			b.WriteString("```diff\n")
			b.WriteString(f.Patch)
			b.WriteString("\n```\n\n")
		} else {
			b.WriteString("_(binary or empty diff)_\n\n")
		}
	}
	return b.String()
}
