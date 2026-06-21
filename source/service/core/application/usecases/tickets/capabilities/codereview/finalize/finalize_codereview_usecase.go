package finalize

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	ticketMove ticketmove.TicketMoveService
	autoMerge  bool
	log        output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	ticketMove ticketmove.TicketMoveService,
	autoMerge bool,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		ticketMove: ticketMove,
		autoMerge:  autoMerge,
	}
}

func (u *UseCase) WithLogger(l output.Logger) *UseCase {
	if l != nil {
		u.log = l
	}
	return u
}

func (u *UseCase) svcLog() output.Logger {
	if u.log != nil {
		return u.log
	}
	return output.Discard
}
