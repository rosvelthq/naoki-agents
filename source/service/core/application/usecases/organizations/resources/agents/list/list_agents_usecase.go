package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	agents     output.OrgAgentRepository
	avatars    output.AgentAvatarPointer
	images     interfaces.ObjectStorageService
	currentOrg input.CurrentOrganization
}

// NewUseCase builds the list-agents use case. All ports are required: when
// object storage is disabled the caller injects a noop image service and agent
// avatar URLs are simply omitted (D-27) rather than passing nil.
func NewUseCase(agents output.OrgAgentRepository, avatars output.AgentAvatarPointer, images interfaces.ObjectStorageService, currentOrg input.CurrentOrganization) *UseCase {
	if agents == nil {
		panic("list_agents: org agent repository is required")
	}
	if avatars == nil {
		panic("list_agents: agent avatar pointer is required")
	}
	if images == nil {
		panic("list_agents: object storage service is required (use a noop when disabled)")
	}
	if currentOrg == nil {
		panic("list_agents: current organization is required")
	}
	return &UseCase{agents: agents, avatars: avatars, images: images, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
