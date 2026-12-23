package ticketcontext

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type scopeTickets struct {
	byID map[string]*ticket.Ticket
}

func (s *scopeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	return s.byID[id], nil
}

func (*scopeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*scopeTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*scopeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*scopeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*scopeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*scopeTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*scopeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*scopeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*scopeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*scopeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*scopeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*scopeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*scopeTickets) RemoveRelation(context.Context, string) error { panic("unused") }
func (*scopeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*scopeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*scopeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*scopeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*scopeTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*scopeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	panic("unused")
}
func (*scopeTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*scopeTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*scopeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*scopeTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*scopeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*scopeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*scopeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*scopeTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*scopeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

type scopeTrackers struct {
	byID map[string]*tickettracker.TicketTracker
}

func (s *scopeTrackers) GetByID(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
	return s.byID[id], nil
}

func (*scopeTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	panic("unused")
}
func (*scopeTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}
func (*scopeTrackers) Delete(context.Context, string) error { panic("unused") }

func TestResolveTicket_SameProjectOK(t *testing.T) {
	repos := Repos{
		Tickets: &scopeTickets{byID: map[string]*ticket.Ticket{
			"t-1": {ID: "t-1", TicketTrackerID: "tt-1", Name: "peer"},
		}},
		Trackers: &scopeTrackers{byID: map[string]*tickettracker.TicketTracker{
			"tt-1": {ID: "tt-1", ProjectID: "p-a"},
		}},
		Log: output.Discard,
	}
	scope := JobScope{ProjectID: "p-a", PrimaryTicketID: "t-primary"}

	tk, projectID, err := ResolveTicket(context.Background(), repos, scope, "t-1")
	if err != nil {
		t.Fatalf("ResolveTicket: %v", err)
	}
	if tk == nil || tk.ID != "t-1" || projectID != "p-a" {
		t.Fatalf("unexpected result: %+v project=%q", tk, projectID)
	}
}

func (*scopeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*scopeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*scopeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*scopeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*scopeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
