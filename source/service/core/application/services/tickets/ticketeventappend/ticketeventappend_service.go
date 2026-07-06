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

// NewService returns the ticket event append service wired to its ports.
func NewService(events output.TicketEventRepository, broadcast interfaces.BroadcastService) interfaces.TicketEventAppendService {
	return &service{events: events, broadcast: broadcast}
}
