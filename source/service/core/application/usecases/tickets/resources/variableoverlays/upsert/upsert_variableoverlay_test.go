package upsert_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/library/overlaystest"
	"naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/upsert"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/variable"
)

func TestExecute_HappyPath(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tr"}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, ProjectID: "p"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ExistsByProjectAndRepositoryFn: func(_ context.Context, projectID, repositoryID string) (bool, error) {
			return projectID == "p" && repositoryID == "r", nil
		},
	}
	var got variable.Overlay
	overlays := &overlaystest.FakeOverlays{
		UpsertFn: func(_ context.Context, o variable.Overlay) error {
			got = o
			return nil
		},
	}
	uc := upsert.NewUseCase(tickets, trackers, links, overlays)
	resp, err := uc.Execute(context.Background(), upsert.Command{
		TicketID: "t", RepositoryID: "r", Name: "FOO", ValueTarget: "development", Value: "1",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Name != "FOO" || got.Value != "1" {
		t.Fatalf("resp=%+v got=%+v", resp, got)
	}
}

func TestExecute_UnlinkedRepository(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, TicketTrackerID: "tr"}, nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, ProjectID: "p"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ExistsByProjectAndRepositoryFn: func(context.Context, string, string) (bool, error) {
			return false, nil
		},
	}
	uc := upsert.NewUseCase(tickets, trackers, links, &overlaystest.FakeOverlays{})
	_, err := uc.Execute(context.Background(), upsert.Command{
		TicketID: "t", RepositoryID: "r", Name: "FOO", ValueTarget: "development", Value: "1",
	})
	if err == nil {
		t.Fatal("expected error for unlinked repository")
	}
	if !errors.Is(err, variable.ErrRepositoryNotLinked) {
		t.Fatalf("want ErrRepositoryNotLinked, got %v", err)
	}
}
