package interfaces

import (
	"context"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/memory"
)

// SessionMemoryScope is what a session may see of its organization's memory:
// org-wide notes, its project's, and those of the repositories linked to the
// project.
type SessionMemoryScope struct {
	OrganizationID string
	ProjectID      string
	Repositories   []SessionMemoryRepository
}

// SessionMemoryRepository is one repository linked to the session's project.
type SessionMemoryRepository struct {
	ID   string
	Name string // owner/repo
}

// DirectiveProposalRequest is naoki_propose_directive's input plus where it
// was proposed from.
type DirectiveProposalRequest struct {
	Scope     SessionMemoryScope
	AccountID string
	ThreadID  string
	Name      string
	Kind      string
	Content   string
	Why       string
}

// SessionMemoryService is the session agent's memory: a prompt section, read
// tools bound to the session's scope, and directive proposals. Reads never
// write (no usage counters for sessions yet).
type SessionMemoryService interface {
	// Section renders the session system prompt's memory section, or "" when
	// there is nothing to show.
	Section(ctx context.Context, scope SessionMemoryScope) (string, error)
	Search(ctx context.Context, scope SessionMemoryScope, query string) ([]memory.NoteRef, error)
	// Read returns memory.ErrNoteNotFound for a note outside scope, whatever
	// the reason (another org, another project, archived).
	Read(ctx context.Context, scope SessionMemoryScope, id string) (*memory.OrgNote, error)
	// ProposeDirective stores a DIRECTIVE_PROPOSAL for admin review and
	// returns its id. memory.ErrLimitReached when the org already has
	// memory.ProposalsPendingMax waiting.
	ProposeDirective(ctx context.Context, req DirectiveProposalRequest) (string, error)
	// Tools returns memory_search, memory_read and naoki_propose_directive
	// bound to scope.
	Tools(scope SessionMemoryScope, accountID, threadID string) []agentloopsvc.Tool
}
