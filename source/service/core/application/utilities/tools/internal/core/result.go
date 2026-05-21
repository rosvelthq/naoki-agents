package core

import "naokiagents/service/core/domain/ticketexecution"

// MaxResultBytes caps every tool result before it goes back to the model.
const MaxResultBytes = 64 * 1024

// TruncationSentinel is appended to any result trimmed to MaxResultBytes.
const TruncationSentinel = "\n... (truncated)"

// Result is a single tool invocation outcome.
type Result struct {
	Content string
	Abort   bool
	Stop    ticketexecution.StoppedReason
}

func TruncateContent(s string) string {
	if len(s) <= MaxResultBytes {
		return s
	}
	return s[:MaxResultBytes-len(TruncationSentinel)] + TruncationSentinel
}
