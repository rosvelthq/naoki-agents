package get

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

// BoardRelation is an outgoing relation from a board ticket, resolved against
// the board's own ticket set so the client can render links without extra
// fetches. ToTicketName is empty when the target is outside the board.
type BoardRelation struct {
	Type         string
	ToTicketID   string
	ToTicketName string
}

// BoardTicket carries everything a card needs to render, so the board no
// longer fans out one detail/labels/relations request per card.
type BoardTicket struct {
	ID                string
	Name              string
	Kind              string
	Status            string
	Substatus         string
	Agentic           *ticket.Agentic
	Priority          int
	Confidence        *int
	Effort            *ticket.Effort
	AssignedAgentID   *string
	AssignedMemberIDs []string
	ProjectID         string
	ProjectName       string
	TrackerID         string
	TrackerAlias      string
	Labels            []string
	Relations         []BoardRelation
	CreatedAt         time.Time
	DueDate           *time.Time
	UpdatedAt         time.Time
	// LastActivityAt is the later of UpdatedAt and the newest message in any of
	// the ticket's threads.
	LastActivityAt time.Time
}

type BoardProject struct {
	ID   string
	Name string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Tickets  []BoardTicket
	Projects []BoardProject
	// MembersByProject maps a project id to its assignable member account ids.
	// Combined with the org member roster it drives every card's assignment
	// dropdown locally.
	MembersByProject map[string][]string
	// MyRoleByProject maps a project id to the caller's project role name
	// (admin/member/viewer). Only set for projects the caller is a member of;
	// org owners bypass project roles and are absent here.
	MyRoleByProject map[string]string
}
