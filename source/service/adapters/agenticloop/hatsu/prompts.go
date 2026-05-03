package hatsu

import (
	"fmt"
	"strings"

	"naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/domain/ticket"
)

// systemPrompt frames the loop's mission. The exact phrasing is part
// of the contract: review-visible changes here surface as part of
// EXECUTION behavior diffs.
const systemPrompt = `You are Naoki, an autonomous coding agent implementing a single ticket's plan.
You operate inside one or more sandboxed containers — one per project repository — each with the repo checked out at /workspace on a feature branch.
The available workspaces are listed below under "## Workspaces". On every workspace-bound tool call you must pass a "workspace" argument naming one of them; the dispatcher routes the call to that container.
Use the provided tools to read, write, run, and inspect files in any workspace. When the implementation is complete and validated across every workspace you needed to touch, call the "done" tool with a one-paragraph summary.
If you decide the task cannot be completed, call "give_up" with the reason. Do not narrate your work — act.`

// implementationCommitGuidance is appended for tickets that are
// expected to ship code. Without an explicit commit, the diff stays
// in the working tree and never reaches the branch — the worker will
// then skip the push and no PR will be opened.
const implementationCommitGuidance = `

## Committing
You MUST commit every change you intend to ship before calling "done", in every workspace you touched:
  - Use the "git_commit" tool with the workspace name. Multiple commits are allowed; group related changes per commit.
  - Pre-commit and commit-msg hooks run. If a commit is rejected (lint, format, conventional-commits, secret scan, etc.), read the feedback, fix the offending content, and retry — do not bypass hooks.
  - Before "done", call "git_status" on every workspace you modified to confirm the working tree is clean. Anything left uncommitted will not ship.`

// investigationGuidance is appended for tickets that produce no
// artifact. Commits on these would create empty branches or noisy
// PRs; the findings belong in the "done" summary.
const investigationGuidance = `

## Investigation only
This ticket is INVESTIGATION: do not commit, do not modify any working tree as a deliverable. Put your findings, conclusions, and any recommended next steps in the "done" summary. Branches are expected to have no delta.`

// buildSystemPrompt assembles the per-attempt system message: the
// static frame plus the ticket, the prior evaluation summary (when
// present), and the per-attempt workspace catalog.
func buildSystemPrompt(in process.LoopInput) string {
	var b strings.Builder
	b.WriteString(systemPrompt)
	if in.Ticket != nil && in.Ticket.Purpose == ticket.PurposeInvestigation {
		b.WriteString(investigationGuidance)
	} else {
		b.WriteString(implementationCommitGuidance)
	}
	b.WriteString("\n\n## Ticket\n")
	if in.Ticket != nil {
		fmt.Fprintf(&b, "ID: %s\nTitle: %s\n\n%s\n",
			in.Ticket.ID,
			strings.TrimSpace(in.Ticket.Name),
			strings.TrimSpace(in.Ticket.Description))
	}
	if strings.TrimSpace(in.EvaluationSummary) != "" {
		b.WriteString("\n## Implementation plan (from evaluation)\n")
		b.WriteString(strings.TrimSpace(in.EvaluationSummary))
		b.WriteString("\n")
	}
	if len(in.Workspaces) > 0 {
		b.WriteString("\n## Workspaces\n")
		b.WriteString("Use the short name (first column) as the `workspace` argument on every tool call.\n\n")
		for _, w := range in.Workspaces {
			fmt.Fprintf(&b, "- `%s` — %s · default branch `%s`",
				w.Name, w.FullName, w.DefaultBranch)
			if len(w.Workflows) > 0 {
				fmt.Fprintf(&b, " · workflows: %s", strings.Join(w.Workflows, ", "))
			}
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func budgetHint(used, budget int) string {
	remaining := budget - used
	if remaining < 0 {
		remaining = 0
	}
	return fmt.Sprintf("You have approximately %d tokens remaining out of %d.", remaining, budget)
}
