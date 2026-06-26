package getticket

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/ports/output"
)

type toolHost struct {
	scope ticketcontext.JobScope
	repos ticketcontext.Repos
}

func (h *toolHost) OrganizationID() string { return h.scope.OrganizationID }
func (h *toolHost) ProjectID() (string, bool) {
	return h.scope.ProjectID, h.scope.ProjectID != ""
}
func (h *toolHost) PrimaryTicketID() (string, bool) {
	return h.scope.PrimaryTicketID, h.scope.PrimaryTicketID != ""
}
func (h *toolHost) Repos() ticketcontext.Repos { return h.repos }

type crossOrgTickets struct {
	byID map[string]*ticket.Ticket
}

func (s *crossOrgTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	return s.byID[id], nil
}

func (*crossOrgTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*crossOrgTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*crossOrgTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*crossOrgTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*crossOrgTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*crossOrgTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*crossOrgTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*crossOrgTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*crossOrgTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*crossOrgTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*crossOrgTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*crossOrgTickets) RemoveRelation(context.Context, string) error { panic("unused") }
func (*crossOrgTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*crossOrgTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*crossOrgTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*crossOrgTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*crossOrgTickets) CreateThread(context.Context, ticket.Thread) (string, error) { panic("unused") }
func (*crossOrgTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	panic("unused")
}
func (*crossOrgTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*crossOrgTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*crossOrgTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}

type crossOrgTrackers struct {
	byID map[string]*tickettracker.TicketTracker
}

func (s *crossOrgTrackers) GetByID(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
	return s.byID[id], nil
}

func (*crossOrgTrackers) Create(context.Context, tickettracker.TicketTracker) (string, error) {
	panic("unused")
}
func (*crossOrgTrackers) ListByProject(context.Context, string, int, int) ([]tickettracker.TicketTracker, int, error) {
	panic("unused")
}
func (*crossOrgTrackers) Delete(context.Context, string) error { panic("unused") }

func TestGetTicketTool_CrossOrg(t *testing.T) {
	repos := ticketcontext.Repos{
		Tickets: &crossOrgTickets{byID: map[string]*ticket.Ticket{
			"t-other": {ID: "t-other", TicketTrackerID: "tt-other", Description: "secret-body"},
		}},
		Trackers: &crossOrgTrackers{byID: map[string]*tickettracker.TicketTracker{
			"tt-other": {ID: "tt-other", OrganizationID: "org-b", ProjectID: "p-b"},
		}},
		Log: output.Discard,
	}
	host := &toolHost{
		scope: ticketcontext.JobScope{OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-primary"},
		repos: repos,
	}
	raw, _ := json.Marshal(map[string]string{"ticket_id": "t-other"})

	res, err := Run(context.Background(), host, raw)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Content != ticketcontext.InaccessibleMessage {
		t.Fatalf("content = %q", res.Content)
	}
}
