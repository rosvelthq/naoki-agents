package list

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var ErrProjectNotFound = errors.New("project not found in this organization")

// listLimit bounds the history returned: the app shows the latest setup and
// whatever is still in flight, never the whole log.
const listLimit = 5

// UseCase reports the project's repositories being created from templates.
type UseCase struct {
	projects    output.ProjectRepository
	setups      output.VCSLinkSetupRepository
	links       output.VCSRepositoryLinkRepository
	naokifiles  output.NaokifileRepository
	imageBuilds output.RepoImageBuildRepository
	jobs        output.JobQueue
}

func NewUseCase(
	projects output.ProjectRepository,
	setups output.VCSLinkSetupRepository,
	links output.VCSRepositoryLinkRepository,
	naokifiles output.NaokifileRepository,
	imageBuilds output.RepoImageBuildRepository,
	jobs output.JobQueue,
) *UseCase {
	return &UseCase{
		projects:    projects,
		setups:      setups,
		links:       links,
		naokifiles:  naokifiles,
		imageBuilds: imageBuilds,
		jobs:        jobs,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
