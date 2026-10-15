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

// SessionMemorySaveRequest is memory_save's input plus its session evidence.
type SessionMemorySaveRequest struct {
	Scope     SessionMemoryScope
	AccountID string
	ThreadID  string
	TurnID    string
	Kind      string
	Title     string
	Body      string
	ScopeKind string
	Workspace string
}

// SessionMemorySaveResult describes whether memory_save created or refreshed a note.
type SessionMemorySaveResult struct {
	NoteID  string
	Updated bool
}

// MemoryUseCollector gathers delivered org-note ids for a turn. Implementations
// must be safe for concurrent tool calls.
type MemoryUseCollector interface {
	Use(id string)
	IDs() []string
}

// SessionMemoryService is the session agent's memory: a prompt section, read
// tools bound to the session's scope, directive proposals, and one batched
// usage-counter write after the turn.
type SessionMemoryService interface {
	// Section renders the session system prompt's memory section, or "" when
	// there is nothing to show.
	Section(ctx context.Context, scope SessionMemoryScope, uses MemoryUseCollector) (string, error)
	Search(ctx context.Context, scope SessionMemoryScope, query string) ([]memory.NoteRef, error)
	// Read returns memory.ErrNoteNotFound for a note outside scope, whatever
	// the reason (another org, another project, archived).
	Read(ctx context.Context, scope SessionMemoryScope, id string) (*memory.OrgNote, error)
	// ProposeDirective stores a DIRECTIVE_PROPOSAL for admin review and
	// returns its id. memory.ErrLimitReached when the org already has
	// memory.ProposalsPendingMax waiting.
	ProposeDirective(ctx context.Context, req DirectiveProposalRequest) (string, error)
	// Save stores a bounded, session-authored LESSON or MAP.
	Save(ctx context.Context, req SessionMemorySaveRequest) (SessionMemorySaveResult, error)
	// Tools returns the session memory tools
	// bound to scope.
	Tools(scope SessionMemoryScope, accountID, threadID, turnID string, uses MemoryUseCollector) []agentloopsvc.Tool
	NewUseCollector() MemoryUseCollector
	RecordUse(ctx context.Context, organizationID string, ids []string) error
}
