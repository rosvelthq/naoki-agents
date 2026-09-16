package finalize

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets     output.TicketRepository
	trackers    output.TicketTrackerRepository
	ticketMove  ticketmove.TicketMoveService
	autoMerge   bool
	actionRuns  output.ActionRunRepository
	actionBinds output.ActionBindingRepository
	dispatch    interfaces.JobDispatchService
	log         output.Logger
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

// WithActionRuns enables post-merge Naoki Actions enqueue (supabase_on_merge).
func (u *UseCase) WithActionRuns(
	runs output.ActionRunRepository,
	bindings output.ActionBindingRepository,
	dispatch interfaces.JobDispatchService,
) *UseCase {
	u.actionRuns = runs
	u.actionBinds = bindings
	u.dispatch = dispatch
	return u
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
