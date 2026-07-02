package upsert

import (
	"regexp"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// envNameRE accepts shell-style identifiers: leading letter or
// underscore, then alphanumerics/underscores. Matches the convention
// used by NAOKIFILE WORKFLOWS.ENVIRONMENT.VARIABLES keys.
var envNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

type UseCase struct {
	projects output.ProjectRepository
	envs     output.ProjectEnvRepository
}

func NewUseCase(projects output.ProjectRepository, envs output.ProjectEnvRepository) *UseCase {
	return &UseCase{projects: projects, envs: envs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
