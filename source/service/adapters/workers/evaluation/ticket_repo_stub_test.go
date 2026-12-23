package evaluation

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticket"
)

type ticketRepoStub struct {
	trackerID string
	getErr    error
	notFound  bool
}

func (s ticketRepoStub) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	if s.notFound {
		return nil, nil
	}
	return &ticket.Ticket{ID: id, TicketTrackerID: s.trackerID}, nil
}

func (ticketRepoStub) Create(context.Context, ticket.Ticket) (string, error) { return "", nil }
func (ticketRepoStub) Update(context.Context, ticket.Ticket) error           { return nil }
func (ticketRepoStub) Delete(context.Context, string) error                  { return nil }
func (ticketRepoStub) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}
func (ticketRepoStub) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	return nil, nil
}
func (ticketRepoStub) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (ticketRepoStub) AddLabel(context.Context, string, string) error    { return nil }
func (ticketRepoStub) RemoveLabel(context.Context, string, string) error { return nil }
func (ticketRepoStub) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	return nil, 0, nil
}
func (ticketRepoStub) AddRelation(context.Context, ticket.Relation) (string, error) { return "", nil }
func (ticketRepoStub) LinkChildren(context.Context, string, []string) error         { return nil }
func (ticketRepoStub) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	return nil, nil
}
func (ticketRepoStub) RemoveRelation(context.Context, string) error { return nil }
func (ticketRepoStub) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	return nil, 0, nil
}
func (ticketRepoStub) ListChildren(context.Context, string) ([]ticket.Relation, error) {
	return nil, nil
}
func (ticketRepoStub) ListBlockers(context.Context, string) ([]ticket.Relation, error) {
	return nil, nil
}
func (ticketRepoStub) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	return nil, nil
}
func (ticketRepoStub) CreateThread(context.Context, ticket.Thread) (string, error) { return "", nil }
func (ticketRepoStub) GetThreadByID(context.Context, string) (*ticket.Thread, error) {
	return nil, nil
}
func (ticketRepoStub) ListThreads(context.Context, string, int, int) ([]ticket.Thread, int, error) {
	return nil, 0, nil
}
func (ticketRepoStub) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	return "", time.Time{}, nil
}
func (ticketRepoStub) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (ticketRepoStub) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (ticketRepoStub) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (ticketRepoStub) DeleteUserMessage(context.Context, string) error                { return nil }
func (ticketRepoStub) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (ticketRepoStub) ListMessages(context.Context, string, int, int) ([]ticket.Message, int, error) {
	return nil, 0, nil
}
func (ticketRepoStub) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }
