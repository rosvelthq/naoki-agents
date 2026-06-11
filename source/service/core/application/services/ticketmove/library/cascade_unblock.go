package helpers

import "naokiagents/service/core/domain/ticket"

// CanCascadeUnblock reports whether a BLOCKED ticket may auto-unblock when all
// BLOCKED_BY blockers are DONE. Only dependency/proactive agentic tags qualify.
func CanCascadeUnblock(t *ticket.Ticket) bool {
	if t == nil || t.Status != ticket.StatusBlocked {
		return false
	}
	if t.Agentic == nil {
		return false
	}
	switch *t.Agentic {
	case ticket.AgenticDependency, ticket.AgenticProactive:
		return true
	default:
		return false
	}
}

// CascadeBlockAgentic copies dependency/proactive agentic tags for downstream BLOCKED cascades.
func CascadeBlockAgentic(blocker *ticket.Ticket) *ticket.Agentic {
	if blocker == nil || blocker.Agentic == nil {
		return nil
	}
	switch *blocker.Agentic {
	case ticket.AgenticDependency, ticket.AgenticProactive:
		copy := *blocker.Agentic
		return &copy
	default:
		return nil
	}
}
