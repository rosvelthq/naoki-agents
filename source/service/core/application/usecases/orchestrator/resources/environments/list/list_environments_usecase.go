package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	EnvironmentDomain string
	PublicBaseURL     string
}

type UseCase struct {
	cfg          Config
	environments output.EnvironmentRepository
}

func NewUseCase(cfg Config, environments output.EnvironmentRepository) *UseCase {
	if environments == nil {
		panic("list_environments: environment repository is required")
	}
	return &UseCase{cfg: cfg, environments: environments}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
