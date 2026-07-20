package ticketthreads_test

import (
	"context"
	"fmt"
	"testing"

	"naokiagents/service/core/application/library/ticketthreads"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
)

func TestEnsureDefaults_CreatesSystemAndDiscussion(t *testing.T) {
	var created []ticket.ThreadType
	var threads []ticket.Thread
	tickets := &testutil.MockTicketRepository{
		ListThreadsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Thread, int, error) {
			out := append([]ticket.Thread(nil), threads...)
			return out, len(out), nil
		},
		CreateThreadFn: func(_ context.Context, th ticket.Thread) (string, error) {
			created = append(created, th.Type)
			id := "new-" + string(th.Type)
			th.ID = id
			threads = append(threads, th)
			return id, nil
		},
	}

	if err := ticketthreads.EnsureDefaults(context.Background(), tickets, "tk-1"); err != nil {
		t.Fatalf("EnsureDefaults: %v", err)
	}
	if len(created) != 2 || created[0] != ticket.ThreadSystem || created[1] != ticket.ThreadDiscussion {
		t.Fatalf("created = %v, want [SYSTEM DISCUSSION]", created)
	}

	if err := ticketthreads.EnsureDefaults(context.Background(), tickets, "tk-1"); err != nil {
		t.Fatalf("EnsureDefaults 2: %v", err)
	}
	if len(created) != 2 {
		t.Fatalf("created after second ensure = %d, want 2", len(created))
	}
}

func TestFindOrCreateSystem_ReturnsExisting(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		ListThreadsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Thread, int, error) {
			return []ticket.Thread{{ID: "sys-1", TicketID: "tk-1", Type: ticket.ThreadSystem}}, 1, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			t.Fatal("CreateThread must not be called")
			return "", nil
		},
	}
	th, err := ticketthreads.FindOrCreateSystem(context.Background(), tickets, "tk-1")
	if err != nil {
		t.Fatalf("FindOrCreateSystem: %v", err)
	}
	if th.ID != "sys-1" {
		t.Fatalf("ID = %q, want sys-1", th.ID)
	}
}

func TestFindOrCreateSystem_RecoversExistingAfterCreateRace(t *testing.T) {
	calls := 0
	tickets := &testutil.MockTicketRepository{
		ListThreadsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Thread, int, error) {
			calls++
			if calls == 1 {
				return nil, 0, nil
			}
			return []ticket.Thread{{ID: "sys-race", TicketID: "tk-1", Type: ticket.ThreadSystem}}, 1, nil
		},
		CreateThreadFn: func(_ context.Context, _ ticket.Thread) (string, error) {
			return "", fmt.Errorf("ticket already has a SYSTEM thread")
		},
	}
	th, err := ticketthreads.FindOrCreateSystem(context.Background(), tickets, "tk-1")
	if err != nil {
		t.Fatalf("FindOrCreateSystem: %v", err)
	}
	if th.ID != "sys-race" {
		t.Fatalf("ID = %q, want sys-race", th.ID)
	}
}
