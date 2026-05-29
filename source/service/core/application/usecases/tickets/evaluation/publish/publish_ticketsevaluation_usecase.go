// Package publish posts evaluation commentary on the ticket SYSTEM thread.
//
// Flow: docs/source/service/flows/jobs/run-ticket-evaluation.md
package publish

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets   output.TicketRepository
	broadcast interfaces.BroadcastService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(tickets output.TicketRepository, broadcast interfaces.BroadcastService) *UseCase {
	return &UseCase{tickets: tickets, broadcast: broadcast}
}
