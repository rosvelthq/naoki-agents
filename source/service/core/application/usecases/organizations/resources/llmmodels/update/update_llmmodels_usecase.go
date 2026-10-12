package update

import "naokiagents/service/core/ports/output"

type UseCase struct {
	repo    output.LLMOrgModelRepository
	catalog output.LLMModelCatalog
}

func NewUseCase(repo output.LLMOrgModelRepository, catalog output.LLMModelCatalog) *UseCase {
	if repo == nil || catalog == nil {
		panic("update llm models: required dependency is nil")
	}
	return &UseCase{repo: repo, catalog: catalog}
}
