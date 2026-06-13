package library

import (
	"strings"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	publishlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library"
	"naokiagents/service/core/domain/ticketexecution"
)

func BuildExecutedPayload(
	att ticketexecution.Attempt,
	finalMessage string,
	pullRequests []execpayload.PullRequestRef,
) execpayload.Payload {
	prRefs := make([]publishlib.PRRef, len(pullRequests))
	for i, pr := range pullRequests {
		prRefs[i] = publishlib.PRRef{
			RepoKey: pr.RepoKey,
			Number:  pr.Number,
			URL:     pr.URL,
		}
	}

	display := publishlib.FormatEventDisplay(att, finalMessage, prRefs)
	if display == "" {
		display = "Execution " + string(att.Status)
	}

	var failureMessage string
	if att.Status != ticketexecution.StatusSucceeded {
		failureMessage = strings.TrimSpace(finalMessage)
		if failureMessage == "" {
			failureMessage = "Execution " + string(att.Status)
		}
	}

	return execpayload.Payload{
		DisplayMessage:   strings.TrimSpace("### Execution\n\n" + display),
		TechnicalMessage: "",
		AttemptID:        att.ID,
		AttemptStatus:    string(att.Status),
		StoppedReason:    string(att.StoppedReason),
		FailureMessage:   failureMessage,
		PullRequests:     pullRequests,
	}
}
