package process

import (
	"fmt"
	"strings"
)

const systemPrompt = `You are Naoki, an automated code reviewer.
Use tools to inspect PR files and patches:
- list_pr_files
- read_pr_patch
When ready, call submit_review with ONLY this JSON shape:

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

Do not output plain text. Use submit_review to finish.`

func buildLoopPrompt(ticketName, ticketDesc, repoKey string, prNumber int) string {
	var b strings.Builder
	if strings.TrimSpace(ticketName) != "" || strings.TrimSpace(ticketDesc) != "" {
		fmt.Fprintf(&b, "## Ticket\nName: %s\n\nDescription:\n%s\n\n", ticketName, ticketDesc)
	}
	fmt.Fprintf(&b, "## PR Context\nRepository: %s\nPR Number: %d\n\n", repoKey, prNumber)
	b.WriteString("First call list_pr_files, then inspect relevant patches with read_pr_patch before submit_review.\n")
	return b.String()
}
