package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase assembles the cross-project board snapshot in a single call:
// tickets from every INTERNAL tracker the caller may read, each hydrated with
// labels, relations and member assignees, plus the per-project membership
// index used to drive assignment dropdowns without per-card fetches.
type UseCase struct {
	projects       output.ProjectRepository
	trackers       output.TicketTrackerRepository
	tickets        output.TicketRepository
	ticketMembers  output.TicketMemberRepository
	projectMembers output.ProjectMemberRepository
	projectRoles   output.ProjectRoleRepository
	perms          output.PermissionEnforcer
	threads        output.ThreadRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	projectMembers output.ProjectMemberRepository,
	projectRoles output.ProjectRoleRepository,
	perms output.PermissionEnforcer,
	threads output.ThreadRepository,
) *UseCase {
	if projects == nil {
		panic("get_board: project repository is required")
	}
	if trackers == nil {
		panic("get_board: ticket tracker repository is required")
	}
	if tickets == nil {
		panic("get_board: ticket repository is required")
	}
	if ticketMembers == nil {
		panic("get_board: ticket member repository is required")
	}
	if projectMembers == nil {
		panic("get_board: project member repository is required")
	}
	if projectRoles == nil {
		panic("get_board: project role repository is required")
	}
	if perms == nil {
		panic("get_board: permission enforcer is required")
	}
	if threads == nil {
		panic("get_board: thread repository is required")
	}
	return &UseCase{
		projects:       projects,
		trackers:       trackers,
		tickets:        tickets,
		ticketMembers:  ticketMembers,
		projectMembers: projectMembers,
		projectRoles:   projectRoles,
		perms:          perms,
		threads:        threads,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
