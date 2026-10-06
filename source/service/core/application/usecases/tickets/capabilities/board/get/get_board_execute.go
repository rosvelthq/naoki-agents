package get

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

// Board aggregation reads everything for the current org in one request.
// These caps bound each read; the board is not a paginated surface.
const (
	boardProjectLimit = 500
	boardTrackerLimit = 100
	boardTicketLimit  = 1000
	boardRelationCap  = 200
	boardLabelCap     = 200
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	summaries, _, err := u.projects.List(ctx, 0, boardProjectLimit)
	if err != nil {
		return Response{}, fmt.Errorf("list projects: %w", err)
	}

	roleNameByID, err := u.projectRoleNames(ctx)
	if err != nil {
		return Response{}, err
	}

	var orgID string
	resp := Response{
		MembersByProject: map[string][]string{},
		MyRoleByProject:  map[string]string{},
	}
	for _, p := range summaries {
		if cmd.ProjectID != "" && p.ID != cmd.ProjectID {
			continue
		}
		allowed, err := u.canReadTickets(ctx, cmd.AccountID, p.ID)
		if err != nil {
			return Response{}, err
		}
		if !allowed {
			continue
		}

		resp.Projects = append(resp.Projects, BoardProject{ID: p.ID, Name: p.Name})

		members, err := u.projectMembers.List(ctx, p.ID)
		if err != nil {
			return Response{}, fmt.Errorf("list project members: %w", err)
		}
		memberIDs := make([]string, 0, len(members))
		for _, m := range members {
			memberIDs = append(memberIDs, m.AccountID)
			if m.AccountID == cmd.AccountID {
				if name, ok := roleNameByID[m.RoleID]; ok {
					resp.MyRoleByProject[p.ID] = name
				}
			}
		}
		resp.MembersByProject[p.ID] = memberIDs

		tracker, err := u.internalTracker(ctx, p.ID)
		if err != nil {
			return Response{}, err
		}
		if tracker == nil {
			continue
		}

		tickets, _, err := u.tickets.ListByTracker(ctx, tracker.ID, 0, boardTicketLimit)
		if err != nil {
			return Response{}, fmt.Errorf("list tickets: %w", err)
		}
		for _, t := range tickets {
			orgID = t.OrganizationID
			bt, err := u.buildTicket(ctx, p.ID, p.Name, *tracker, t)
			if err != nil {
				return Response{}, err
			}
			resp.Tickets = append(resp.Tickets, bt)
		}
	}

	u.resolveRelationNames(resp.Tickets)
	u.applyLastActivity(ctx, resp.Tickets, orgID)
	return resp, nil
}

// applyLastActivity raises LastActivityAt to the newest thread message of each
// ticket in one grouped read. It is decoration: if the read fails the board
// still answers, with LastActivityAt = UpdatedAt.
func (u *UseCase) applyLastActivity(ctx context.Context, tickets []BoardTicket, orgID string) {
	if orgID == "" || len(tickets) == 0 {
		return
	}
	ids := make([]string, len(tickets))
	for i, t := range tickets {
		ids[i] = t.ID
	}
	latest, err := u.threads.LastActivityByTickets(ctx, orgID, ids)
	if err != nil {
		return
	}
	for i := range tickets {
		if at, ok := latest[tickets[i].ID]; ok && at.After(tickets[i].LastActivityAt) {
			tickets[i].LastActivityAt = at
		}
	}
}

// canReadTickets reports whether the caller may read tickets in the project.
// A forbidden result is not an error: the project is simply omitted, matching
// the per-project board access model.
func (u *UseCase) canReadTickets(ctx context.Context, accountID, projectID string) (bool, error) {
	err := u.perms.CanInProject(ctx, accountID, projectID, "tickets", "read")
	if err == nil {
		return true, nil
	}
	if errors.Is(err, output.ErrForbidden) {
		return false, nil
	}
	return false, fmt.Errorf("permission check: %w", err)
}

// projectRoleNames returns a role-id → role-name lookup for the (small, fixed)
// project role catalog, used to label the caller's per-project role.
func (u *UseCase) projectRoleNames(ctx context.Context) (map[string]string, error) {
	roles, err := u.projectRoles.ListRoles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list project roles: %w", err)
	}
	byID := make(map[string]string, len(roles))
	for _, r := range roles {
		byID[r.ID] = r.Name
	}
	return byID, nil
}

func (u *UseCase) internalTracker(ctx context.Context, projectID string) (*tickettracker.TicketTracker, error) {
	trackers, _, err := u.trackers.ListByProject(ctx, projectID, 0, boardTrackerLimit)
	if err != nil {
		return nil, fmt.Errorf("list trackers: %w", err)
	}
	for i := range trackers {
		if trackers[i].Integration == tickettracker.IntegrationInternal {
			return &trackers[i], nil
		}
	}
	return nil, nil
}

func (u *UseCase) buildTicket(ctx context.Context, projectID, projectName string, tracker tickettracker.TicketTracker, t ticket.Ticket) (BoardTicket, error) {
	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
	if err != nil {
		return BoardTicket{}, fmt.Errorf("list ticket members: %w", err)
	}
	labels, _, err := u.tickets.ListLabels(ctx, t.ID, 0, boardLabelCap)
	if err != nil {
		return BoardTicket{}, fmt.Errorf("list ticket labels: %w", err)
	}
	relations, _, err := u.tickets.ListRelations(ctx, t.ID, 0, boardRelationCap)
	if err != nil {
		return BoardTicket{}, fmt.Errorf("list ticket relations: %w", err)
	}

	labelNames := make([]string, 0, len(labels))
	for _, l := range labels {
		labelNames = append(labelNames, l.Label)
	}

	outgoing := make([]BoardRelation, 0, len(relations))
	for _, r := range relations {
		if r.FromTicketID != t.ID {
			continue
		}
		if r.Type != ticket.RelationChildOf && r.Type != ticket.RelationBlockedBy {
			continue
		}
		outgoing = append(outgoing, BoardRelation{
			Type:       string(r.Type),
			ToTicketID: r.ToTicketID,
		})
	}

	return BoardTicket{
		ID:                t.ID,
		Name:              t.Name,
		Kind:              string(t.Kind),
		Status:            string(t.Status),
		Substatus:         t.Substatus,
		Agentic:           t.Agentic,
		Priority:          t.Priority,
		Confidence:        t.Confidence,
		Effort:            t.Effort,
		AssignedAgentID:   t.AssignedAgentID,
		AssignedMemberIDs: memberIDs,
		ProjectID:         projectID,
		ProjectName:       projectName,
		TrackerID:         tracker.ID,
		TrackerAlias:      tracker.Alias,
		Labels:            labelNames,
		Relations:         outgoing,
		CreatedAt:         t.CreatedAt,
		DueDate:           t.DueDate,
		UpdatedAt:         t.UpdatedAt,
		LastActivityAt:    t.UpdatedAt,
	}, nil
}

// resolveRelationNames fills ToTicketName from the board's own ticket set so
// clients can render relation labels without extra lookups.
func (u *UseCase) resolveRelationNames(tickets []BoardTicket) {
	names := make(map[string]string, len(tickets))
	for _, t := range tickets {
		names[t.ID] = t.Name
	}
	for i := range tickets {
		for j := range tickets[i].Relations {
			tickets[i].Relations[j].ToTicketName = names[tickets[i].Relations[j].ToTicketID]
		}
	}
}
