// Package apply persists the structured outcome of an EVALUATION job onto
// the ticket aggregate and enqueues the next pipeline step.
//
// Flow: docs/source/service/flows/jobs/run-ticket-evaluation.md
package apply

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	AmbiguityThreshold int
}

type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	append     interfaces.TicketEventAppendService
	dispatch   interfaces.JobDispatchService
	broadcast  interfaces.BroadcastService
	ticketMove ticketmove.TicketMoveService
	cfg        Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events interfaces.TicketEventAppendService,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	ticketMove ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		append:     events,
		dispatch:   dispatch,
		broadcast:  broadcast,
		ticketMove: ticketMove,
		cfg:        cfg,
	}
}
