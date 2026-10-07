package output

import (
	"context"

	"naokiagents/service/core/domain/memory"
)

// UserNoteRepository stores how one person wants to be spoken to
// (mem_usr_memories). Every method takes accountID and filters by it; there is no
// organization.
type UserNoteRepository interface {
	// List returns the account's notes, profile fields first, then free notes
	// oldest first.
	List(ctx context.Context, accountID string) ([]memory.UserNote, error)
	// UpsertProfile sets one profile field, replacing its previous value.
	UpsertProfile(ctx context.Context, accountID string, key memory.ProfileKey, value string, by memory.UserNoteOrigin) error
	// AddNote stores a free note and returns its id; memory.ErrLimitReached
	// when the account already has memory.FreeUserNotesMax free notes.
	AddNote(ctx context.Context, accountID, body string, by memory.UserNoteOrigin) (string, error)
	// DeleteNote removes a note of accountID; memory.ErrNoteNotFound when the
	// account has no such note. Profile fields are deleted the same way.
	DeleteNote(ctx context.Context, accountID, id string) error
}

// UserMemoryRepository adds what the person needs to manage their own
// profile to the agent's surface.
type UserMemoryRepository interface {
	UserNoteRepository
	// DeleteProfile clears one profile field; clearing an unset field is not
	// an error.
	DeleteProfile(ctx context.Context, accountID string, key memory.ProfileKey) error
}
