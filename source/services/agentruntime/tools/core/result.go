package core

import "naokiagents/services/agentruntime"

// MaxResultBytes caps every tool result before it goes back to the model.
const MaxResultBytes = 64 * 1024

// TruncationSentinel is appended to any result trimmed to MaxResultBytes.
const TruncationSentinel = "\n... (truncated)"

// Result is a single tool invocation outcome.
type Result struct {
	Content string
	Abort   bool
	Stop    agentruntime.StopReason
}

func TruncateContent(s string) string {
	if len(s) <= MaxResultBytes {
		return s
	}
	return s[:MaxResultBytes-len(TruncationSentinel)] + TruncationSentinel
}
