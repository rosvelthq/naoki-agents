package get

import "naokiagents/service/core/ports/output"

type UseCase struct {
	repo output.OrgRuntimeSettingsRepository
}

func NewUseCase(repo output.OrgRuntimeSettingsRepository) *UseCase {
	if repo == nil {
		panic("get organization runtime settings: repository is required")
	}
	return &UseCase{repo: repo}
}
