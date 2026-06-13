package list

import (
	"errors"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

var ErrProjectNotFound = errors.New("project not found in this organization")

type UseCase struct {
	projects      output.ProjectRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
) *UseCase {
	return &UseCase{projects: projects, links: links, installations: installations}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
