package preflightgate

import "naokiagents/service/core/domain/ticketexecution"

// Failure is a terminal preflight verdict (not a Go error).
type Failure struct {
	Reason ticketexecution.StoppedReason
	Note   string
}
