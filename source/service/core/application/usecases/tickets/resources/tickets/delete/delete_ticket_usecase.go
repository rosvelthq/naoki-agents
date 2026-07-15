package delete

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers  output.TicketTrackerRepository
	tickets   output.TicketRepository
	overlays  output.TicketVariableOverlayRepository
	txMgr     output.TxManager
	broadcast interfaces.BroadcastService
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	overlays output.TicketVariableOverlayRepository,
	txMgr output.TxManager,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{
		trackers:  trackers,
		tickets:   tickets,
		overlays:  overlays,
		txMgr:     txMgr,
		broadcast: broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
