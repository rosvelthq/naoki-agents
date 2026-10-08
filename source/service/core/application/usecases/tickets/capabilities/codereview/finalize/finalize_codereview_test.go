package finalize

import (
	"context"
	"errors"
	"testing"
	"time"

	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/codereview"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
)

type fakeTickets struct {
	t        *ticket.Ticket
	updated  *ticket.Ticket
	threads  []ticket.Thread
	messages []ticket.Message
}

func (f *fakeTickets) GetByID(_ context.Context, id string) (*ticket.Ticket, error) {
	if f.t == nil || f.t.ID != id {
		return nil, nil
	}
	cp := *f.t
	return &cp, nil
}

func (f *fakeTickets) Update(_ context.Context, t ticket.Ticket) error {
	cp := t
	f.t = &cp
	f.updated = &cp
	return nil
}

type fakeTicketMove struct {
	ft *fakeTickets
}

func (m fakeTicketMove) Move(_ context.Context, ticketID string, move ticket.MoveCommand) (*ticketmove.MoveResult, error) {
	t, err := m.ft.GetByID(context.Background(), ticketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errors.New("ticket not found")
	}
	if _, err := t.ApplyMove(move); err != nil {
		return nil, err
	}
	if err := m.ft.Update(context.Background(), *t); err != nil {
		return nil, err
	}
	return &ticketmove.MoveResult{ID: t.ID, Status: string(t.Status), Substatus: t.Substatus}, nil
}

var _ ticketmove.TicketMoveService = fakeTicketMove{}

func seedFinalize(status ticket.Status, agentic ticket.Agentic, autoMerge bool) (*fakeTickets, *UseCase) {
	ag := agentic
	ft := &fakeTickets{t: &ticket.Ticket{
		ID: "t-1", TicketTrackerID: "tt-1", Status: status, Agentic: &ag,
	}}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	return ft, NewUseCase(ft, trackers, fakeTicketMove{ft: ft}, autoMerge)
}

func TestExecute_ApproveAutoMergeOK_MovesDone(t *testing.T) {
	ft, uc := seedFinalize(ticket.StatusInReview, ticket.AgenticApproved, true)
	_, err := uc.Execute(context.Background(), Command{
		JobID: "job-1", TicketID: "t-1", AttemptID: "att-1",
		Verdict: codereview.VerdictApprove, MergeAttempted: true,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusDone {
		t.Fatalf("status = %v, want DONE", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticAutomatic {
		t.Fatalf("agentic = %v, want AUTOMATIC", ft.updated.Agentic)
	}
}

func TestExecute_MergeFailed_StaysInReview(t *testing.T) {
	ft, uc := seedFinalize(ticket.StatusInReview, ticket.AgenticApproved, true)
	_, err := uc.Execute(context.Background(), Command{
		JobID: "job-1", TicketID: "t-1", AttemptID: "att-1",
		Verdict: codereview.VerdictApprove, MergeAttempted: true,
		MergeErr: &vcs.PullRequestNotMergedError{Message: "branch protection"}, RepoKey: "o/r", PRNumber: 1,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusInReview {
		t.Fatalf("status = %v, want IN_REVIEW", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticMergeFailed {
		t.Fatalf("agentic = %v, want MERGE_FAILED", ft.updated.Agentic)
	}
}

func TestExecute_AutoMergeOff_NoMove(t *testing.T) {
	ft, uc := seedFinalize(ticket.StatusInReview, ticket.AgenticApproved, false)
	_, err := uc.Execute(context.Background(), Command{
		JobID: "job-1", TicketID: "t-1", Verdict: codereview.VerdictApprove,
		MergeAttempted: true,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated != nil {
		t.Fatalf("unexpected move: %+v", ft.updated)
	}
}

func TestExecute_Reject_NoMove(t *testing.T) {
	ft, uc := seedFinalize(ticket.StatusInReview, ticket.AgenticRejected, true)
	_, err := uc.Execute(context.Background(), Command{
		JobID: "job-1", TicketID: "t-1", Verdict: codereview.VerdictReject,
		MergeAttempted: true,
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if ft.updated != nil {
		t.Fatalf("unexpected move: %+v", ft.updated)
	}
}

func TestExecute_MergeFailed_NoteFailureStillSucceeds(t *testing.T) {
	ft := &fakeTickets{t: &ticket.Ticket{
		ID: "t-1", TicketTrackerID: "tt-1", Status: ticket.StatusInReview,
		Agentic: ptrAgentic(ticket.AgenticApproved),
	}}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id}, nil
		},
	}
	uc := NewUseCase(&noteFailTickets{fakeTickets: ft}, trackers, fakeTicketMove{ft: ft}, true)
	_, err := uc.Execute(context.Background(), Command{
		JobID: "job-1", TicketID: "t-1", Verdict: codereview.VerdictApprove,
		MergeAttempted: true, MergeErr: errors.New("branch protection"),
	})
	if err != nil {
		t.Fatalf("execute should succeed when only merge note fails: %v", err)
	}
	if ft.updated == nil || ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticMergeFailed {
		t.Fatalf("ticket should be MERGE_FAILED: %+v", ft.updated)
	}
}

type noteFailTickets struct {
	*fakeTickets
}

func (f *noteFailTickets) CreateMessage(context.Context, ticket.Message) (string, time.Time, error) {
	return "", time.Time{}, errors.New("db down")
}

func ptrAgentic(a ticket.Agentic) *ticket.Agentic { return &a }

func TestMarkReviewFailed(t *testing.T) {
	ft, uc := seedFinalize(ticket.StatusInReview, ticket.AgenticReviewing, true)
	if err := uc.MarkReviewFailed(context.Background(), "t-1", "apply failed"); err != nil {
		t.Fatalf("mark: %v", err)
	}
	if ft.updated == nil || ft.updated.Status != ticket.StatusInReview {
		t.Fatalf("status = %v", ft.updated.Status)
	}
	if ft.updated.Agentic == nil || *ft.updated.Agentic != ticket.AgenticReviewFailed {
		t.Fatalf("agentic = %v, want REVIEW_FAILED", ft.updated.Agentic)
	}
}

func TestFinalizeCodereviewPackageCompiles(t *testing.T) {
	var _ *UseCase
}

func (*fakeTickets) Create(context.Context, ticket.Ticket) (string, error) { panic("unused") }
func (*fakeTickets) Delete(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) ListByTracker(context.Context, string, int, int) ([]ticket.Ticket, int, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndStatuses(context.Context, string, []ticket.Status) ([]ticket.Ticket, error) {
	panic("unused")
}
func (*fakeTickets) ListByProjectAndKind(ctx context.Context, projectID string, kind ticket.Kind, offset, limit int) ([]ticket.Ticket, int, error) {
	return nil, 0, nil
}

func (*fakeTickets) AddLabel(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveLabel(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListLabels(context.Context, string, int, int) ([]ticket.Label, int, error) {
	panic("unused")
}
func (*fakeTickets) AddRelation(context.Context, ticket.Relation) (string, error) {
	panic("unused")
}
func (*fakeTickets) LinkChildren(context.Context, string, []string) error { panic("unused") }
func (*fakeTickets) GetRelationByID(context.Context, string) (*ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) RemoveRelation(context.Context, string) error                  { panic("unused") }
func (*fakeTickets) GetThreadByID(context.Context, string) (*ticket.Thread, error) { panic("unused") }
func (*fakeTickets) ListRelations(context.Context, string, int, int) ([]ticket.Relation, int, error) {
	panic("unused")
}
func (*fakeTickets) ListChildren(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockers(context.Context, string) ([]ticket.Relation, error) { panic("unused") }
func (*fakeTickets) ListBlockedBy(context.Context, string) ([]ticket.Relation, error) {
	panic("unused")
}
func (*fakeTickets) CreateThread(_ context.Context, th ticket.Thread) (string, error) {
	return "sys-1", nil
}
func (f *fakeTickets) ListThreads(_ context.Context, ticketID string, _, _ int) ([]ticket.Thread, int, error) {
	if len(f.threads) == 0 {
		return []ticket.Thread{{ID: "sys-1", TicketID: ticketID, Type: ticket.ThreadSystem}}, 1, nil
	}
	return f.threads, len(f.threads), nil
}
func (f *fakeTickets) CreateMessage(_ context.Context, msg ticket.Message) (string, time.Time, error) {
	f.messages = append(f.messages, msg)
	return "msg-1", time.Now(), nil
}
func (*fakeTickets) GetMessageByID(context.Context, string) (*ticket.Message, error) {
	return nil, nil
}
func (*fakeTickets) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*fakeTickets) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*fakeTickets) DeleteUserMessage(context.Context, string) error                { return nil }
func (*fakeTickets) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (f *fakeTickets) ListMessages(_ context.Context, _ string, _, _ int) ([]ticket.Message, int, error) {
	return f.messages, len(f.messages), nil
}
func (f *fakeTickets) CountByOrganization(context.Context, string) (int64, error) { return 0, nil }

func (*fakeTickets) DeleteThread(context.Context, string) error               { panic("unused") }
func (*fakeTickets) UpdateThread(context.Context, ticket.Thread) error        { panic("unused") }
func (*fakeTickets) AddThreadMember(context.Context, string, string) error    { panic("unused") }
func (*fakeTickets) RemoveThreadMember(context.Context, string, string) error { panic("unused") }
func (*fakeTickets) ListThreadMemberAccountIDs(context.Context, string) ([]string, error) {
	panic("unused")
}
