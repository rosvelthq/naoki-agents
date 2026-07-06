package removeavatar

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	objects    interfaces.ObjectStorageService
	pointer    output.AgentAvatarPointer
	currentOrg input.CurrentOrganization
}

func NewUseCase(objects interfaces.ObjectStorageService, pointer output.AgentAvatarPointer, currentOrg input.CurrentOrganization) *UseCase {
	if objects == nil {
		panic("remove_agent_avatar: object storage service is required")
	}
	if pointer == nil {
		panic("remove_agent_avatar: agent avatar pointer is required")
	}
	if currentOrg == nil {
		panic("remove_agent_avatar: current organization is required")
	}

	return &UseCase{objects: objects, pointer: pointer, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
