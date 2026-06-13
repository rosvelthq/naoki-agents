package delete

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var ErrProjectNotFound = errors.New("project not found in this organization")
var ErrLinkNotFound = errors.New("repository link not found")

type UseCase struct {
	projects  output.ProjectRepository
	links     output.VCSRepositoryLinkRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{projects: projects, links: links, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
