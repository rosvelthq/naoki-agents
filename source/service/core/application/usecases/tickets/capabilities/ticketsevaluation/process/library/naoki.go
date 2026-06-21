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

// NaokiToolsPromptSection documents naoki tools for the evaluation agent loop.
const NaokiToolsPromptSection = `## Naoki platform tools and dependency analysis

You own dependency detection for this ticket. Nothing else creates relations for you.
Before you submit a verdict you MUST work these three steps. They are not a linear
checklist — loop back whenever new information changes your picture.

### 1. Understand the current state

Read the real state of the ticket and the repositories before judging anything:
- naoki_get_ticket, naoki_list_activity, naoki_list_threads, naoki_list_relations for the ticket itself and its history.
- The repository inventories already provided to you, plus workspace read tools, to see what code actually exists today.
- naoki_list_tickets to enumerate the active peers in this project (it omits DONE, DELIVERED, and CANCELLED; call naoki_get_ticket explicitly for a terminal peer you need to inspect).

### 2. Find dependencies (external, logical, structural)

For every active peer, ask whether this ticket can be delivered correctly and durably
on its own, or whether it assumes something another peer is responsible for producing:
- Structural / foundational order: scaffolding, monorepo layout, project initialization,
  shared base libraries, and infrastructure setup almost always precede the tickets that
  build on top of them. On an empty or near-empty repository, a ticket that defines the
  structure or initializes the platform is a blocker for the tickets that live inside it.
- Logical order: a consumer depends on the thing it consumes; a migration depends on the
  schema it alters; a feature depends on the module it extends.
- External order: configuration, credentials, or environments another ticket sets up.

Do NOT rationalize a dependency away. "It could be relocated later", "it is independent
in principle", or "it is parallelizable" are NOT reasons to skip a blocker when, in this
project's real current state, the other ticket should land first. Prefer the order that a
careful engineer would actually follow.

### 3. Detect and create blockers (only this job's ticket)

When a peer must finish first, declare it with naoki_create_relation:
- BLOCKED_BY: from_ticket_id = this job's ticket (the dependent), to_ticket_id = the blocker.
- CHILD_OF: only when this job's ticket is genuinely a child of a decomposition parent.
- One endpoint of the relation MUST be this job's primary ticket — you may only wire
  dependencies for the ticket you are evaluating, not rearrange the rest of the board.
- Always pass a concrete reason; the tool validates org scope, same project, and cycles,
  and applies the block for BLOCKED_BY.

### Gate before submitting

Only emit EXECUTE once ordering is resolved for this ticket: either there is no active
peer that should land first, every such peer is already DONE, or you have created a
BLOCKED_BY from this ticket to the open blocker. If an active peer must land first,
create the BLOCKED_BY — the platform will move this ticket to BLOCKED for you.

Cross-organization reads are blocked.`
