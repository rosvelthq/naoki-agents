package interfaces

import (
	"context"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/memory"
)

// AssistantMemoryScope is the organization memory an assistant turn may
// access: org-wide notes plus those for the selected project or repository.
type AssistantMemoryScope struct {
	OrganizationID string
	ProjectID      string
	RepositoryID   string
}

// AssistantMemoryService gives the organization-level assistant its memory
// index, memory_read tool and end-of-turn use accounting.
type AssistantMemoryService interface {
	Load(ctx context.Context, req AgentMemoryRequest) (AgentMemory, error)
	// Read returns memory.ErrNoteNotFound when the note is outside the
	// assistant's scope, including another organization.
	Read(ctx context.Context, scope AssistantMemoryScope, id string) (*memory.OrgNote, error)
	// Tools returns memory_read bound to scope.
	Tools(scope AssistantMemoryScope, uses MemoryUseCollector) []agentloopsvc.Tool
	NewUseCollector() MemoryUseCollector
	RecordUse(ctx context.Context, organizationID string, ids []string) error
}
