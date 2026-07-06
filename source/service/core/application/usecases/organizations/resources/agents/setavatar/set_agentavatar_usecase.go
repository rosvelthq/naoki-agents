package setavatar

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	objects    interfaces.ObjectStorageService
	buckets    output.BucketRepository
	agents     output.OrgAgentRepository
	pointer    output.AgentAvatarPointer
	currentOrg input.CurrentOrganization
}

func NewUseCase(
	objects interfaces.ObjectStorageService,
	buckets output.BucketRepository,
	agents output.OrgAgentRepository,
	pointer output.AgentAvatarPointer,
	currentOrg input.CurrentOrganization,
) *UseCase {
	if objects == nil {
		panic("set_agent_avatar: object storage service is required")
	}
	if buckets == nil {
		panic("set_agent_avatar: bucket repository is required")
	}
	if agents == nil {
		panic("set_agent_avatar: org agent repository is required")
	}
	if pointer == nil {
		panic("set_agent_avatar: agent avatar pointer is required")
	}
	if currentOrg == nil {
		panic("set_agent_avatar: current organization is required")
	}
	return &UseCase{objects: objects, buckets: buckets, agents: agents, pointer: pointer, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
