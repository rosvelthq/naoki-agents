package interfaces

import (
	"context"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/memory"
)

// UserMemoryService is how one person wants to be spoken to: the profile
// fields and up to memory.FreeUserNotesMax free notes. Account-scoped; there
// is no organization, and every method only reaches accountID's own rows.
type UserMemoryService interface {
	Get(ctx context.Context, accountID string) (UserMemory, error)
	// PutProfile applies changes (a nil value clears the field) and returns
	// the result. Every value is validated before any is written.
	PutProfile(ctx context.Context, accountID string, changes map[memory.ProfileKey]*string, by memory.UserNoteOrigin) (UserMemory, error)
	// AddNote stores a free note. memory.ErrLimitReached at the cap,
	// memory.ErrSensitive when it carries a secret.
	AddNote(ctx context.Context, accountID, body string, by memory.UserNoteOrigin) (memory.UserNote, error)
	// DeleteNote removes one of accountID's notes; memory.ErrNoteNotFound
	// for anyone else's.
	DeleteNote(ctx context.Context, accountID, noteID string) error
	// Tools returns naoki_remember_preference bound to accountID.
	Tools(accountID string) []agentloopsvc.Tool
}

// UserMemory is the person's profile plus their free notes, oldest first.
type UserMemory struct {
	Profile memory.UserProfile
	Notes   []memory.UserNote
}
