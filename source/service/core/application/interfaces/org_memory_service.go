package interfaces

import (
	"context"

	"naokiagents/service/core/domain/memory"
)

// NoteEdit is a person's edit of a note; nil leaves the field as it is.
type NoteEdit struct {
	Title *string
	Body  *string
}

// ProposalEdit is the optional edit an admin makes to a directive proposal
// while approving it; nil keeps what the agent proposed.
type ProposalEdit struct {
	Name    *string
	Content *string
}

// OrgMemoryService is how the people of an organization review and curate
// its memory. Every method takes orgID; a note of another org is
// memory.ErrNoteNotFound, never a different error that would reveal it.
type OrgMemoryService interface {
	List(ctx context.Context, orgID string, filter memory.OrgNoteFilter) ([]memory.OrgNoteView, error)
	// Patch edits an ACTIVE LESSON/FACT/MAP. The result is scrubbed
	// (memory.ErrSensitive when a secret survives), becomes a HUMAN note with
	// full trust, and memory.ErrDuplicateNote when it collides with another.
	Patch(ctx context.Context, orgID, id string, edit NoteEdit) (*memory.OrgNoteView, error)
	Archive(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error)
	Restore(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error)
	Delete(ctx context.Context, orgID, id string) error
	// Approve turns a PROPOSED directive proposal into an org directive and
	// archives the note as approved by accountID. Returns the directive id.
	Approve(ctx context.Context, orgID, accountID, id string, edit ProposalEdit) (string, *memory.OrgNoteView, error)
	Reject(ctx context.Context, orgID, id string) (*memory.OrgNoteView, error)
}
