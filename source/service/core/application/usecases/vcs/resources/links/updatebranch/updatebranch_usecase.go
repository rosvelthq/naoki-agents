package updatebranch

import (
	"errors"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var (
	ErrProjectNotFound = errors.New("project not found in this organization")
	ErrLinkNotFound    = errors.New("repository link not found")
)

type UseCase struct {
	projects output.ProjectRepository
	links    output.VCSRepositoryLinkRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
) *UseCase {
	return &UseCase{projects: projects, links: links}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
