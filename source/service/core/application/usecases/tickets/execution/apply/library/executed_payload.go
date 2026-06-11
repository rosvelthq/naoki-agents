package library

import (
	"fmt"
	"strings"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/domain/ticketexecution"
)

func BuildExecutedPayload(
	att ticketexecution.Attempt,
	workspaces []ticketexecution.WorkspaceOutcome,
	failureMessage string,
) execpayload.Payload {
	fail := strings.TrimSpace(failureMessage)
	display := fail
	if display == "" {
		display = "Execution " + string(att.Status)
	}
	return execpayload.Payload{
		DisplayMessage:   strings.TrimSpace("### Execution\n\n" + display),
		TechnicalMessage: buildExecutedTechnical(att, fail, workspaces),
		AttemptID:        att.ID,
		AttemptStatus:    string(att.Status),
		FailureMessage:   fail,
		Workspaces:       workspaces,
	}
}

func buildExecutedTechnical(att ticketexecution.Attempt, fail string, workspaces []ticketexecution.WorkspaceOutcome) string {
	var b strings.Builder
	b.WriteString("## Execution context\n\n")
	fmt.Fprintf(&b, "**Attempt:** %s\n", att.ID)
	fmt.Fprintf(&b, "**Status:** %s\n\n", att.Status)
	if fail != "" {
		b.WriteString("### Failure\n\n")
		b.WriteString(fail)
		b.WriteString("\n\n")
	}
	if len(workspaces) > 0 {
		b.WriteString("### Workspaces\n\n")
		for _, w := range workspaces {
			fmt.Fprintf(&b, "- repo `%s` branch `%s`\n", w.RepositoryID, w.BranchName)
		}
	}
	return strings.TrimSpace(b.String())
}
