// Package jobreadiness implements shared worker readiness gates (image builds, etc.).
package jobreadiness

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	tickets     output.TicketRepository
	trackers    output.TicketTrackerRepository
	links       output.VCSRepositoryLinkRepository
	imageBuilds output.RepoImageBuildRepository
}

var _ interfaces.JobReadinessService = (*service)(nil)

func New(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	imageBuilds output.RepoImageBuildRepository,
) interfaces.JobReadinessService {
	return &service{
		tickets:     tickets,
		trackers:    trackers,
		links:       links,
		imageBuilds: imageBuilds,
	}
}
