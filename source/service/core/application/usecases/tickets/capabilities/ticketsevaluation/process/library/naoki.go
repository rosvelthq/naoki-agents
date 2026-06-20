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

// NaokiRepos bundles repositories for naoki read tools in evaluation jobs.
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

// NaokiToolsPromptSection documents read-only naoki tools for the evaluation loop.
const NaokiToolsPromptSection = `## Naoki platform tools (read-only)

You may call naoki_* tools to read ticket board context within the job organization.
Default list scope is the job project; use scope=organization only when you need peers in other projects of the same org.
Cross-organization reads are blocked.

When the ticket spec references prior discussion, another ticket, or dependencies, call naoki_get_ticket, naoki_list_relations, and naoki_list_threads before deciding verdict.
Use naoki_list_tickets to discover related work in the project or organization.`
