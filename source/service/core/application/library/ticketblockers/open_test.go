package ticketblockers

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/domain/ticket"
)

type openBlockerTickets struct {
	blockers map[string][]ticket.Relation
	byID     map[string]*ticket.Ticket
}

func (r *openBlockerTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	return r.byID[id], nil
}

func (r *openBlockerTickets) ListBlockers(_ context.Context, ticketID string) ([]ticket.Relation, error) {
	return r.blockers[ticketID], nil
}

func (*openBlockerTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*openBlockerTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*openBlockerTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*openBlockerTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*openBlockerTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*openBlockerTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*openBlockerTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*openBlockerTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*openBlockerTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*openBlockerTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*openBlockerTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*openBlockerTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*openBlockerTickets) RemoveRelation(context.Context, string) error { panic("unused") }
func (*openBlockerTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	panic("unused")
}
func (*openBlockerTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*openBlockerTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*openBlockerTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*openBlockerTickets) CreateThread(context.Context, ticket.Thread) (string, error) {
	panic("unused")
}
func (*openBlockerTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*openBlockerTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*openBlockerTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*openBlockerTickets) UpdateMessageContent(context.Context, string, string) error { return nil }
func (*openBlockerTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*openBlockerTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*openBlockerTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*openBlockerTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*openBlockerTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func TestHasOpenBlockers_NoRelations(t *testing.T) {
	open, err := HasOpenBlockers(context.Background(), &openBlockerTickets{}, "t-1")
	if err != nil {
		t.Fatal(err)
	}
	if open {
		t.Fatal("expected no open blockers")
	}
}

func TestHasOpenBlockers_OpenBlocker(t *testing.T) {
	repo := openBlockerTickets{
		blockers: map[string][]ticket.Relation{
			"dep": {{FromTicketID: "dep", ToTicketID: "blocker", Type: ticket.RelationBlockedBy}},
		},
		byID: map[string]*ticket.Ticket{
			"blocker": {ID: "blocker", Status: ticket.StatusToDo},
		},
	}
	open, err := HasOpenBlockers(context.Background(), &repo, "dep")
	if err != nil {
		t.Fatal(err)
	}
	if !open {
		t.Fatal("expected open blockers")
	}
}

func TestHasOpenBlockers_AllBlockersDone(t *testing.T) {
	repo := openBlockerTickets{
		blockers: map[string][]ticket.Relation{
			"dep": {{FromTicketID: "dep", ToTicketID: "blocker", Type: ticket.RelationBlockedBy}},
		},
		byID: map[string]*ticket.Ticket{
			"blocker": {ID: "blocker", Status: ticket.StatusDone},
		},
	}
	open, err := HasOpenBlockers(context.Background(), &repo, "dep")
	if err != nil {
		t.Fatal(err)
	}
	if open {
		t.Fatal("expected no open blockers when blocker is DONE")
	}
}

func (*openBlockerTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*openBlockerTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*openBlockerTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*openBlockerTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*openBlockerTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
