package sessionstate

import (
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

// TitleAfterRewind is the ticket name to use after a rewind, or "" when the
// name must stay as it is. priorStateTitle is the title on the latest state
// event of the chat thread before the rewind (still on the old thread).
func TitleAfterRewind(name, priorStateTitle, forkStateTitle string, opening func() string) (string, bool) {
	if forkStateTitle == "" || name == forkStateTitle {
		return "", false
	}
	if !AutomaticName(name, priorStateTitle, opening) {
		return "", false
	}
	return forkStateTitle, true
}

// ApplyRewindTitle updates tk when TitleAfterRewind allows it. Returns whether
// the ticket was changed.
func ApplyRewindTitle(tk *ticket.Ticket, priorStateTitle string, forkState *conversations.StateView, opening func() string) bool {
	if tk == nil || forkState == nil {
		return false
	}
	next, ok := TitleAfterRewind(tk.Name, priorStateTitle, forkState.Title, opening)
	if !ok {
		return false
	}
	tk.Name = next
	return true
}
