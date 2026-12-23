package jobreadiness

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

type blockerTickets struct {
	blockers []ticket.Relation
	byID     map[string]*ticket.Ticket
}

func (b *blockerTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	return b.byID[id], nil
}
func (b *blockerTickets) ListBlockers(_ context.Context, _ string) ([]ticket.Relation, error) {
	return b.blockers, nil
}

func (*blockerTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*blockerTickets) Update(context.Context, ticket.Ticket) error           { panic("unused") }
func (*blockerTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*blockerTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*blockerTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*blockerTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*blockerTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*blockerTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*blockerTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*blockerTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*blockerTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*blockerTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*blockerTickets) RemoveRelation(context.Context, string) error { panic("unused") }
func (*blockerTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	panic("unused")
}
func (*blockerTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*blockerTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*blockerTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*blockerTickets) CreateThread(context.Context, ticket.Thread) (string, error) {
	panic("unused")
}
func (*blockerTickets) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	panic("unused")
}
func (*blockerTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	panic("unused")
}
func (*blockerTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*blockerTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*blockerTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*blockerTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*blockerTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (*blockerTickets) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	panic("unused")
}
func (*blockerTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func TestForTicketOpenBlockers_PassWhenNoRelations(t *testing.T) {
	svc := New(&blockerTickets{}, nil, nil, nil)
	rr, err := svc.ForTicketOpenBlockers(context.Background(), "t-1", interfaces.BlockerReadyOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !rr.Pass {
		t.Fatalf("got %+v", rr)
	}
}

func TestForTicketOpenBlockers_SnoozesWhenOpen(t *testing.T) {
	svc := New(&blockerTickets{
		blockers: []ticket.Relation{{FromTicketID: "t-1", ToTicketID: "b-1", Type: ticket.RelationBlockedBy}},
		byID:     map[string]*ticket.Ticket{"b-1": {ID: "b-1", Status: ticket.StatusInProgress}},
	}, nil, nil, nil)
	rr, err := svc.ForTicketOpenBlockers(context.Background(), "t-1", interfaces.BlockerReadyOpts{
		PendingSnooze: 5 * time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rr.Pass || rr.BlockKind != interfaces.WorkerBlockMinor || rr.SnoozeDuration != 5*time.Minute {
		t.Fatalf("got %+v", rr)
	}
}

func (*blockerTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*blockerTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*blockerTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*blockerTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*blockerTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
