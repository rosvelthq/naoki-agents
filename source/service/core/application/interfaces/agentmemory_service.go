package interfaces

import (
	"context"

	"naokiagents/service/core/domain/memory"
)

// AgentMemoryService composes what an agent turn knows from memory: Naoki's
// own index, the organization's index for the turn's scope, and the person's
// profile. It issues one query per owner and merges them here; no query spans
// owners. A failure of any source fails the call so the caller decides whether
// to run the turn without memory.
type AgentMemoryService interface {
	Load(ctx context.Context, req AgentMemoryRequest) (AgentMemory, error)
}

// AgentMemoryRequest says whose turn this is. OrganizationID is required;
// AccountID is empty for turns with no person (workers), which skips the
// profile.
type AgentMemoryRequest struct {
	OrganizationID string
	AccountID      string
	ProjectID      string
	RepositoryID   string
	// Audience is the agent kind asking ("naokifile", "assistant", ...).
	Audience string
	// Tags narrow Naoki's own notes by stack (e.g. "node", "rails").
	Tags []string
}

// AgentMemory is the merged result. Platform and Org are indexes (titles); the
// agent opens what it needs.
type AgentMemory struct {
	Platform []memory.NoteRef
	Org      []memory.NoteRef
	Profile  memory.UserProfile
}
