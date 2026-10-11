package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	repo         output.LLMOrgCredentialRepository
	keys         interfaces.OrgKeysService
	entitlements interfaces.EntitlementsService
}

func NewUseCase(repo output.LLMOrgCredentialRepository, keys interfaces.OrgKeysService, entitlements interfaces.EntitlementsService) *UseCase {
	if repo == nil || entitlements == nil {
		panic("create LLM credential: repository and entitlements are required")
	}
	return &UseCase{repo: repo, keys: keys, entitlements: entitlements}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
