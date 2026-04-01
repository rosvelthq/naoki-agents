package hatsu2

import (
	"fmt"
	"strings"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/project"
)

func buildSystemPrompt(issCtx issue.IssueContext, directives []project.Directive) string {
	var b strings.Builder

	b.WriteString(`You are an autonomous coding agent. Use the provided tools to complete the task.
When finished, call the "done" tool with a summary of what you accomplished.
If the task is ambiguous or you need clarification from the author, call "return_to_author".
If you find yourself repeating the same action, change your strategy.`)

	b.WriteString("\n\n## Task\n")
	b.WriteString(issCtx.Objective)

	if issCtx.Context != "" {
		b.WriteString("\n\n## Context\n")
		b.WriteString(issCtx.Context)
	}

	if len(issCtx.RelevantFiles) > 0 {
		b.WriteString("\n\n## Relevant Files\n")
		for _, f := range issCtx.RelevantFiles {
			fmt.Fprintf(&b, "- %s\n", f)
		}
	}

	if len(issCtx.Constraints) > 0 {
		b.WriteString("\n\n## Constraints\n")
		for _, c := range issCtx.Constraints {
			fmt.Fprintf(&b, "- %s\n", c)
		}
	}

	if len(directives) > 0 {
		b.WriteString("\n\n## Workspace Directives\n")
		for _, d := range directives {
			fmt.Fprintf(&b, "### [%s] %s\n", d.Kind.Lower(), d.Name)
			if d.Description != "" {
				fmt.Fprintf(&b, "%s\n", d.Description)
			}
			if d.Content != "" {
				fmt.Fprintf(&b, "%s\n", d.Content)
			}
			b.WriteString("\n")
		}
	}

	return b.String()
}

func budgetHint(tokensUsed, tokenBudget int64) string {
	remaining := tokenBudget - tokensUsed
	if remaining < 0 {
		remaining = 0
	}
	return fmt.Sprintf("You have approximately %d tokens remaining out of %d.", remaining, tokenBudget)
}
