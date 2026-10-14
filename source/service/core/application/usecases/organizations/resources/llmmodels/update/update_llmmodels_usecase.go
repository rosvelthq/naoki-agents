package update

import "naokiagents/service/core/ports/output"

type UseCase struct {
	repo        output.LLMOrgModelRepository
	catalog     output.LLMModelCatalog
	credentials output.LLMOrgCredentialRepository
	providers   output.LLMProviderAvailability
}

func NewUseCase(repo output.LLMOrgModelRepository, catalog output.LLMModelCatalog, credentials output.LLMOrgCredentialRepository, providers output.LLMProviderAvailability) *UseCase {
	if repo == nil || catalog == nil {
		panic("update llm models: required dependency is nil")
	}
	return &UseCase{repo: repo, catalog: catalog, credentials: credentials, providers: providers}
}
