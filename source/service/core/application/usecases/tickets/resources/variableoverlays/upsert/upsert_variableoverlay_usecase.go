package upsert

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets  output.TicketRepository
	trackers output.TicketTrackerRepository
	links    output.VCSRepositoryLinkRepository
	overlays output.TicketVariableOverlayRepository
}

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	overlays output.TicketVariableOverlayRepository,
) *UseCase {
	return &UseCase{tickets: tickets, trackers: trackers, links: links, overlays: overlays}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
