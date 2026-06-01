package apply

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticketexecution"
)

type Response struct {
	interfaces.UseCaseBaseResponse

	// AttemptID is the tkt_events row id for the EXECUTED event.
	AttemptID string
}

// executionPayload is the JSON shape persisted under
// tkt_events.payload for Kind=EXECUTED rows.
type executionPayload struct {
	Attempt        ticketexecution.Attempt            `json:"attempt"`
	Workspaces     []ticketexecution.WorkspaceOutcome `json:"workspaces,omitempty"`
	FailureMessage string                             `json:"failure_message,omitempty"`
}
