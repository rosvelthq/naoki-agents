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
		OrganizationID:  tracker.OrganizationID,
		ProjectID:       tracker.ProjectID,
		PrimaryTicketID: primaryTicketID,
	}
}

// NaokiRepos bundles repositories for naoki read tools in execution jobs.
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

// NaokiToolsPromptSection documents read-only naoki tools for the execution loop.
const NaokiToolsPromptSection = `## Naoki platform tools (read-only)

You may call naoki_* tools to read ticket board context within the job organization.
Default list scope is the job project; cross-project reads are allowed within the same org.
Cross-organization reads are blocked.

When the ticket has prior runs, comments, or status history, call naoki_get_ticket and naoki_list_activity first to recover real state before editing code.
Use naoki_list_relations when work may depend on or block other tickets.`
