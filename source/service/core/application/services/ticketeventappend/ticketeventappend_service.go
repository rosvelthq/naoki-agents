package ticketeventappend

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	events    output.TicketEventRepository
	broadcast interfaces.BroadcastService
}

var _ interfaces.TicketEventAppendService = (*service)(nil)

func New(events output.TicketEventRepository, broadcast interfaces.BroadcastService) interfaces.TicketEventAppendService {
	return &service{events: events, broadcast: broadcast}
}
