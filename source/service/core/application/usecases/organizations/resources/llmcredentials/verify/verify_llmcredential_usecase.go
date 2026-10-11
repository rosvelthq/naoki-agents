package verify

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repo    output.LLMOrgCredentialRepository
	keys    interfaces.OrgKeysService
	factory output.OrgLLMClientFactory
}

func NewUseCase(repo output.LLMOrgCredentialRepository, keys interfaces.OrgKeysService, factory output.OrgLLMClientFactory) *UseCase {
	if repo == nil || factory == nil {
		panic("verify LLM credential: repository and client factory are required")
	}
	return &UseCase{repo: repo, keys: keys, factory: factory}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
