package output

import (
	"context"

	"naokiagents/service/core/domain/memory"
)

// OrgNoteRepository stores what an organization learned (mem_org_memories).
// Every method takes orgID and filters by it; there is no way to query
// without one, and a note of another org is indistinguishable from a missing
// one.
type OrgNoteRepository interface {
	// Create stores note (note.OrganizationID must equal orgID) with its
	// sources and returns its id. memory.ErrDuplicateNote when the same content
	// already exists for the same org and repository.
	Create(ctx context.Context, orgID string, note memory.OrgNote) (string, error)
	// Get returns nil, nil when the note is not in orgID.
	Get(ctx context.Context, orgID, id string) (*memory.OrgNote, error)
	// ListIndex returns the ACTIVE notes that apply to scope, newest first.
	ListIndex(ctx context.Context, orgID string, scope memory.OrgScope) ([]memory.NoteRef, error)
	// Search is full text over ACTIVE notes that apply to scope.
	Search(ctx context.Context, orgID string, scope memory.OrgScope, text string, tags []string, limit int) ([]memory.NoteRef, error)
	// Archive moves a note out of the agent's context; memory.ErrNoteNotFound
	// when it is not in orgID or already archived.
	Archive(ctx context.Context, orgID, id string) error
	// Supersede archives oldID and points its superseded_by at newID, both in
	// orgID; memory.ErrNoteNotFound when either is not in orgID. An archived
	// oldID without superseded_by may be linked too: MAP must be archived before
	// its replacement can satisfy the one-active-map database constraint.
	Supersede(ctx context.Context, orgID, oldID, newID string) error
	// ApplyCounters adds the deltas to the notes of orgID in one statement;
	// deltas for notes outside orgID are ignored.
	ApplyCounters(ctx context.Context, orgID string, deltas []memory.CounterDelta) error
}

// OrgNoteManagementRepository is what people who manage an org's memory, and
// the session agent, need beyond the agent's read/write surface. The same
// rule holds: orgID in every signature, and a note of another org reads as
// missing (nil, nil from a getter; memory.ErrNoteNotFound from a change).
type OrgNoteManagementRepository interface {
	OrgNoteRepository
	// List returns one page of notes matching filter, newest first, with the
	// names of their project and repository.
	List(ctx context.Context, orgID string, filter memory.OrgNoteFilter) ([]memory.OrgNoteView, error)
	// GetView is Get with the project and repository names; nil, nil when the
	// note is not in orgID.
	GetView(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error)
	// ListRepositoryContext returns the ACTIVE MAP notes and REPO_DOC facts of
	// the repositories in scope.RepositoryIDs that apply to scope.
	ListRepositoryContext(ctx context.Context, orgID string, scope memory.OrgScope) ([]memory.OrgNote, error)
	// CountProposed counts the directive proposals waiting for review.
	CountProposed(ctx context.Context, orgID string) (int, error)
	// ListActiveAgent returns all active AGENT notes in one exact writable scope.
	ListActiveAgent(ctx context.Context, orgID, projectID, repositoryID string) ([]memory.OrgNote, error)
	// UpdateContent rewrites an ACTIVE LESSON/FACT/MAP as a person's edit
	// (origin HUMAN, trust 100). memory.ErrDuplicateNote when the new content
	// collides with another note.
	UpdateContent(ctx context.Context, orgID, id, title, body, contentHash string) error
	// UpdateAgentContent refreshes an ACTIVE AGENT note without adopting it as
	// a person's edit.
	UpdateAgentContent(ctx context.Context, orgID, id string, kind memory.NoteKind, title, body, contentHash string, trust int, sources []memory.NoteSource) error
	// SetStatus moves a note whose status is one of from to status to, keeping
	// archived_at consistent; approvedBy, when set, records who approved it.
	SetStatus(ctx context.Context, orgID, id string, from []memory.NoteStatus, to memory.NoteStatus, approvedBy string) error
	// Delete removes the note for good.
	Delete(ctx context.Context, orgID, id string) error
}
