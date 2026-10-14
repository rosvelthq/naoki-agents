// Package agentmemory composes the memory an agent turn starts with.
package agentmemory

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/memory/memorytools"
	"naokiagents/service/core/application/services/memory/memoryuse"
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
	now      func() time.Time
}

var _ interfaces.AgentMemoryService = (*AgentMemoryService)(nil)
var _ interfaces.AssistantMemoryService = (*AgentMemoryService)(nil)

func NewService(platform output.PlatformNoteReader, org output.OrgNoteRepository, users output.UserNoteRepository) *AgentMemoryService {
	if platform == nil || org == nil || users == nil {
		panic("agentmemory: platform, org and user note repositories are required")
	}
	return &AgentMemoryService{platform: platform, org: org, users: users, now: time.Now}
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

// Read opens one organization note visible to the assistant. Platform notes
// deliberately read as missing: session memory_read is organization-only and
// the assistant keeps the same contract.
func (s *AgentMemoryService) Read(ctx context.Context, scope interfaces.AssistantMemoryScope, id string) (*memory.OrgNote, error) {
	if strings.TrimSpace(scope.OrganizationID) == "" || !memory.IsID(id) {
		return nil, memory.ErrNoteNotFound
	}
	note, err := s.org.Get(ctx, scope.OrganizationID, id)
	if err != nil {
		return nil, err
	}
	if note == nil || !visible(*note, scope) {
		return nil, memory.ErrNoteNotFound
	}
	return note, nil
}

// Tools returns the same memory_read tool sessions use, bound to the
// assistant's organization/project/repository scope.
func (s *AgentMemoryService) Tools(scope interfaces.AssistantMemoryScope, uses interfaces.MemoryUseCollector) []agentloopsvc.Tool {
	if strings.TrimSpace(scope.OrganizationID) == "" {
		return nil
	}
	return []agentloopsvc.Tool{memorytools.NewReadFunc(func(ctx context.Context, id string) (*memory.OrgNote, error) {
		return s.Read(ctx, scope, id)
	}, func(id string) {
		if uses != nil {
			uses.Use(id)
		}
	})}
}

func (*AgentMemoryService) NewUseCollector() interfaces.MemoryUseCollector {
	return memoryuse.NewCollector()
}

func (s *AgentMemoryService) RecordUse(ctx context.Context, organizationID string, ids []string) error {
	return memoryuse.Record(ctx, s.org, organizationID, ids, s.now())
}

// visible mirrors the organization repository's scope filter for a direct id
// read, so an id guessed from another scope remains indistinguishable from a
// missing note.
func visible(note memory.OrgNote, scope interfaces.AssistantMemoryScope) bool {
	return note.Status == memory.NoteActive &&
		(len(note.Audience) == 0 || slices.Contains(note.Audience, "assistant")) &&
		(note.ProjectID == "" || note.ProjectID == scope.ProjectID) &&
		(note.RepositoryID == "" || note.RepositoryID == scope.RepositoryID)
}
