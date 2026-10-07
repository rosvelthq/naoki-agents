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
