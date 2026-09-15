package enqueue_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/enqueue"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
)

type fakeDispatch struct {
	kinds []job.Kind
}

func (d *fakeDispatch) Enqueue(_ context.Context, requests ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	out := make([]job.Job, 0, len(requests))
	for _, r := range requests {
		d.kinds = append(d.kinds, r.Kind())
		out = append(out, job.Job{ID: "job-gs-1", Kind: r.Kind(), OrganizationID: "org-1"})
	}
	return out, nil
}

func TestEnqueue_QueuesGitSyncBase(t *testing.T) {
	t.Parallel()
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, OrganizationID: "org-1", TicketTrackerID: "tr-1"}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tr-1", OrganizationID: "org-1", ProjectID: "proj-1"}, nil
		},
	}
	dispatch := &fakeDispatch{}
	uc := enqueue.NewUseCase(tickets, trackers, dispatch)
	resp, err := uc.Execute(context.Background(), enqueue.Command{TicketID: "t-1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.JobID != "job-gs-1" || resp.JobKind != string(job.KindGitSyncBase) {
		t.Fatalf("resp = %+v", resp)
	}
	if len(dispatch.kinds) != 1 || dispatch.kinds[0] != job.KindGitSyncBase {
		t.Fatalf("enqueued kinds = %v", dispatch.kinds)
	}
}

func TestEnqueue_RequiresTicketID(t *testing.T) {
	t.Parallel()
	uc := enqueue.NewUseCase(
		&testutil.MockTicketRepository{},
		&testutil.MockTicketTrackerRepository{},
		&fakeDispatch{},
	)
	_, err := uc.Execute(context.Background(), enqueue.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}
