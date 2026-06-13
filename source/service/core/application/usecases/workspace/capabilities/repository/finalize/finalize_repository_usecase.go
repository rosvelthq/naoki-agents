package finalize

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase upserts a succeeded build row and optionally runs smoke.
type UseCase struct {
	builds output.RepoImageBuildRepository
	smoke  SmokeRunner
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(builds output.RepoImageBuildRepository, smoke SmokeRunner) *UseCase {
	return &UseCase{builds: builds, smoke: smoke}
}
