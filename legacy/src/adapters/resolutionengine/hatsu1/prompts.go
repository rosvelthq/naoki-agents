package hatsu1

import (
	"fmt"
	"strings"

	"naokiagents/core/domain/issue"
)

func buildSystemPrompt(issCtx issue.IssueContext) string {
	var b strings.Builder

	b.WriteString(`You are an autonomous coding agent. Use the provided tools to complete the task.
When finished, call the "done" tool with a summary of what you accomplished.
If the task is ambiguous or you need clarification from the author, call "return_to_author".`)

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

	return b.String()
}
