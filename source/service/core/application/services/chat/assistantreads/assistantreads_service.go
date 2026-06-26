package assistantreads

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type service struct {
	tickets  output.TicketRepository
	trackers output.TicketTrackerRepository
	projects output.ProjectRepository
	events   output.TicketEventRepository
	log      output.Logger
}

var _ interfaces.AssistantReadsService = (*service)(nil)

func NewService(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	projects output.ProjectRepository,
	events output.TicketEventRepository,
	log output.Logger,
) interfaces.AssistantReadsService {
	if tickets == nil {
		panic("assistant reads: ticket repository is required")
	}
	if trackers == nil {
		panic("assistant reads: ticket tracker repository is required")
	}
	if projects == nil {
		panic("assistant reads: project repository is required")
	}
	if events == nil {
		panic("assistant reads: ticket event repository is required")
	}
	if log == nil {
		panic("assistant reads: logger is required")
	}
	return &service{
		tickets:  tickets,
		trackers: trackers,
		projects: projects,
		events:   events,
		log:      log,
	}
}
