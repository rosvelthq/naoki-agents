package library

import (
	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

// JobScopeFromTracker builds immutable job scope from the primary ticket tracker.
func JobScopeFromTracker(tracker *tickettracker.TicketTracker, primaryTicketID string) ticketcontext.JobScope {
	if tracker == nil {
		return ticketcontext.JobScope{PrimaryTicketID: primaryTicketID}
	}
	return ticketcontext.JobScope{
		ProjectID:       tracker.ProjectID,
		PrimaryTicketID: primaryTicketID,
	}
}

// NaokiRepos bundles repositories for naoki tools in evaluation jobs.
func NaokiRepos(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events output.TicketEventRepository,
	projects output.ProjectRepository,
	log output.Logger,
) ticketcontext.Repos {
	if log == nil {
		log = output.Discard
	}
	return ticketcontext.Repos{
		Tickets:  tickets,
		Trackers: trackers,
		Events:   events,
		Projects: projects,
		Log:      log,
	}
}

// NaokiToolsPromptSection documents naoki dependency tools for the evaluation loop.
const NaokiToolsPromptSection = `## Dependencies

You own dependency detection. Before EXECUTE, inspect peers with naoki_list_tickets
(and naoki_get_ticket / relations as needed). If another open ticket must land first,
naoki_create_relation BLOCKED_BY from this ticket. Do not rearrange the board.
Cross-organization reads are blocked.`
