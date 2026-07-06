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

// NewUseCase builds the list-agents use case. avatars and images are optional:
// when object storage is disabled they may be nil and agent avatar URLs are
// simply omitted (D-27).
func NewUseCase(agents output.OrgAgentRepository, avatars output.AgentAvatarPointer, images interfaces.ObjectStorageService, currentOrg input.CurrentOrganization) *UseCase {
	return &UseCase{agents: agents, avatars: avatars, images: images, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
