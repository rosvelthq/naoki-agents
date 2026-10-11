package list

import "naokiagents/service/core/application/interfaces"

// Command names a thread's traces within one organization.
//
// There is deliberately no AccountID. The sibling message-list command carries
// one because the reader must own the conversation; a trace is the opposite
// case — llm_trace:read is org-scoped and admin-only, and an admin reading the
// trace of someone else's thread is the intended use. A field nothing reads
// would claim a check that does not happen.
type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	ThreadID       string
	// Limit is passed through untouched. The store owns the default and the
	// ceiling and documents both; clamping twice means two places to be wrong.
	Limit int
}
