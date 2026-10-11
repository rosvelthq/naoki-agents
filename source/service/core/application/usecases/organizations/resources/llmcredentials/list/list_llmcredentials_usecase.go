package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repo output.LLMOrgCredentialRepository
	keys interfaces.OrgKeysService
}

func NewUseCase(repo output.LLMOrgCredentialRepository, keys interfaces.OrgKeysService) *UseCase {
	if repo == nil {
		panic("list LLM credentials: repository is required")
	}
	return &UseCase{repo: repo, keys: keys}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
