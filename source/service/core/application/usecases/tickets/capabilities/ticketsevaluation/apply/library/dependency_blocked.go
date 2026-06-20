package library

import "naokiagents/service/core/domain/ticket"

// IsDependencyBlocked reports whether dependencyanalyzer already blocked the
// ticket for a peer dependency (WireOnStart / ApplyBlocker). Evaluation apply
// must not overwrite DEPENDENCY with AMBIGUOUS/COMPLEX/UNWORKABLE or enqueue
// execution while peer blockers remain open.
func IsDependencyBlocked(t *ticket.Ticket) bool {
	if t == nil || t.Status != ticket.StatusBlocked || t.Agentic == nil {
		return false
	}
	return *t.Agentic == ticket.AgenticDependency
}
