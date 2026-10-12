package update

import "naokiagents/service/core/ports/output"

type UseCase struct {
	repo        output.LLMOrgModelRepository
	catalog     output.LLMModelCatalog
	credentials output.LLMOrgCredentialRepository
}

func NewUseCase(repo output.LLMOrgModelRepository, catalog output.LLMModelCatalog, credentials ...output.LLMOrgCredentialRepository) *UseCase {
	if repo == nil || catalog == nil {
		panic("update llm models: required dependency is nil")
	}
	var credentialRepo output.LLMOrgCredentialRepository
	if len(credentials) > 0 {
		credentialRepo = credentials[0]
	}
	return &UseCase{repo: repo, catalog: catalog, credentials: credentialRepo}
}
