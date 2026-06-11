// Package apply persists the structured outcome of an EXECUTION job onto
// the ticket aggregate.
//
//   - Transition the ticket via TicketMoveService (Execute).
//   - After publish opens PRs, append one terminal row to `tkt_events`
//     (Kind=EXECUTED) via RecordExecutedEvent with attempt metadata and PR refs.
//     Move-before-event avoids orphan audit rows when a transition fails;
//     replay skips a second EXECUTED row when the same attempt ID is already
//     stored (FindExecutedByAttemptID).
//
// CODE_REVIEW enqueueing happens in the publish step, where PR numbers are
// known. Apply is the durable-state-only step and runs even on GaveUp so
// the audit row lands.
//
// TicketMoveService is required: status transitions (and agentic tags on
// failure paths) always go through moveSvc. Wire must inject it; nil returns
// an error from Execute.
//
// Flow: docs/source/service/flows/jobs/run-ticket-execution.md
package apply

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets   output.TicketRepository
	trackers  output.TicketTrackerRepository
	events    output.TicketEventRepository
	append    interfaces.TicketEventAppendService
	broadcast interfaces.BroadcastService
	moveSvc   ticketmove.TicketMoveService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires apply. moveSvc must be non-nil at runtime (see package doc).
func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events output.TicketEventRepository,
	appendSvc interfaces.TicketEventAppendService,
	broadcast interfaces.BroadcastService,
	moveSvc ticketmove.TicketMoveService,
) *UseCase {
	return &UseCase{
		tickets:   tickets,
		trackers:  trackers,
		events:    events,
		append:    appendSvc,
		broadcast: broadcast,
		moveSvc:   moveSvc,
	}
}
