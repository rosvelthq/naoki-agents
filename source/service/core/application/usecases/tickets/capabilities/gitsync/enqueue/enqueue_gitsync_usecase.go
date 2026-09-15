// Package enqueue queues GIT_SYNC_BASE after the user confirms the behind CTA.
package enqueue

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets  output.TicketRepository
	trackers output.TicketTrackerRepository
	dispatch interfaces.JobDispatchService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	dispatch interfaces.JobDispatchService,
) *UseCase {
	if tickets == nil || trackers == nil || dispatch == nil {
		panic("enqueue gitsync: required dependency is nil")
	}
	return &UseCase{tickets: tickets, trackers: trackers, dispatch: dispatch}
}
