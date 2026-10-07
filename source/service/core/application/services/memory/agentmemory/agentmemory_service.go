// Package agentmemory composes the memory an agent turn starts with.
package agentmemory

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

// Caps keep the turn's context small: an index is a directory, not the notes.
const (
	maxPlatformIndex = 60
	maxOrgIndex      = 30
)

type AgentMemoryService struct {
	platform output.PlatformNoteReader
	org      output.OrgNoteRepository
	users    output.UserNoteRepository
}

var _ interfaces.AgentMemoryService = (*AgentMemoryService)(nil)

func NewService(platform output.PlatformNoteReader, org output.OrgNoteRepository, users output.UserNoteRepository) interfaces.AgentMemoryService {
	if platform == nil || org == nil || users == nil {
		panic("agentmemory: platform, org and user note repositories are required")
	}
	return &AgentMemoryService{platform: platform, org: org, users: users}
}

func (s *AgentMemoryService) Load(ctx context.Context, req interfaces.AgentMemoryRequest) (interfaces.AgentMemory, error) {
	if strings.TrimSpace(req.OrganizationID) == "" {
		return interfaces.AgentMemory{}, fmt.Errorf("%w: organization is required", memory.ErrInvalid)
	}

	platform, err := s.platform.ListIndex(ctx, req.Audience, req.Tags)
	if err != nil {
		return interfaces.AgentMemory{}, fmt.Errorf("platform index: %w", err)
	}
	org, err := s.org.ListIndex(ctx, req.OrganizationID, memory.OrgScope{
		ProjectID: req.ProjectID, RepositoryID: req.RepositoryID, Audience: req.Audience,
	})
	if err != nil {
		return interfaces.AgentMemory{}, fmt.Errorf("org index: %w", err)
	}
	out := interfaces.AgentMemory{Platform: capRefs(platform, maxPlatformIndex), Org: capRefs(org, maxOrgIndex)}

	if req.AccountID != "" {
		notes, err := s.users.List(ctx, req.AccountID)
		if err != nil {
			return interfaces.AgentMemory{}, fmt.Errorf("user notes: %w", err)
		}
		out.Profile = memory.ProfileFromNotes(notes)
	}
	return out, nil
}

func capRefs(refs []memory.NoteRef, max int) []memory.NoteRef {
	if len(refs) > max {
		return refs[:max]
	}
	return refs
}
