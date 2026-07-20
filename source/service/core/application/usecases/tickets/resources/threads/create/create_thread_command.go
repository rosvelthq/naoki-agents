package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID        string
	Type            string
	Name            string
	AssignedAgentID *string
	MemberIDs       []string
}
