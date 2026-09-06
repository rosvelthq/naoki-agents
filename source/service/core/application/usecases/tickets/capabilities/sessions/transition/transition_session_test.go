package transition_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/usecases/testutil"
	transitionsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/transition"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/ticket"
)

type fakeLifecycle struct {
	teardownEnvID  string
	inlineTeardown int
}

func (f *fakeLifecycle) Provision(context.Context, interfaces.EnvironmentProvisionRequest) (*environment.Environment, error) {
	return nil, nil
}

func (f *fakeLifecycle) ProvisionBooting(context.Context, interfaces.EnvironmentProvisionRequest) (*environment.Environment, error) {
	return nil, nil
}

func (f *fakeLifecycle) RequestTeardown(_ context.Context, req interfaces.EnvironmentTeardownRequest) (interfaces.EnvironmentTeardownResult, error) {
	f.teardownEnvID = req.EnvironmentID
	return interfaces.EnvironmentTeardownResult{EnvironmentID: req.EnvironmentID, Status: "RUNNING"}, nil
}

func (f *fakeLifecycle) Teardown(_ context.Context, environmentID string) (interfaces.EnvironmentTeardownResult, error) {
	f.inlineTeardown++
	f.teardownEnvID = environmentID
	return interfaces.EnvironmentTeardownResult{EnvironmentID: environmentID, Status: "STOPPED"}, nil
}

func memberRepo(accountID string) *testutil.MockTicketMemberRepository {
	return &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(_ context.Context, _ string) ([]string, error) {
			return []string{accountID}, nil
		},
	}
}

func newUC(
	tickets *testutil.MockTicketRepository,
	members *testutil.MockTicketMemberRepository,
	envs *testutil.MockEnvironmentRepository,
	life *fakeLifecycle,
	state *testutil.MockSessionStateRepository,
) *transitionsession.UseCase {
	if envs == nil {
		envs = &testutil.MockEnvironmentRepository{}
	}
	if life == nil {
		life = &fakeLifecycle{}
	}
	if state == nil {
		state = &testutil.MockSessionStateRepository{}
	}
	return transitionsession.NewUseCase(
		tickets, members, state, envs, life, broadcastutil.NoopBroadcast, 10*time.Minute,
	)
}

func TestExecute_RejectsNonInteractive(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:     "ticket-1",
				Kind:   ticket.KindStandard,
				Status: ticket.StatusInProgress,
			}, nil
		},
	}
	uc := newUC(tickets, memberRepo("acct-1"), nil, nil, nil)
	_, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "ticket-1",
		Status:    string(ticket.StatusDone),
	})
	if !errors.Is(err, ticket.ErrNotInteractive) {
		t.Fatalf("got %v, want ErrNotInteractive", err)
	}
}

func TestExecute_AllowsExpiredSendLease(t *testing.T) {
	leaseID := "lease-1"
	started := time.Now().Add(-20 * time.Minute)
	var updated ticket.Ticket
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:     "session-1",
				Kind:   ticket.KindInteractive,
				Status: ticket.StatusInProgress,
			}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			updated = tk
			return nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, _ string) (*ticket.SessionState, error) {
			return &ticket.SessionState{
				CurrentSendID:        &leaseID,
				CurrentSendStartedAt: &started,
			}, nil
		},
	}
	uc := newUC(tickets, memberRepo("acct-1"), nil, nil, state)
	resp, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "session-1",
		Status:    string(ticket.StatusCancelled),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "CANCELLED" || updated.Status != ticket.StatusCancelled {
		t.Fatalf("status = %q updated=%q, want CANCELLED", resp.Status, updated.Status)
	}
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = transitionsession.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, nil, nil, broadcastutil.NoopBroadcast, time.Minute)
}

func TestExecute_RejectsDelivered(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:     "session-1",
				Kind:   ticket.KindInteractive,
				Status: ticket.StatusDone,
			}, nil
		},
	}
	uc := newUC(tickets, memberRepo("acct-1"), nil, nil, nil)

	_, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "session-1",
		Status:    string(ticket.StatusDelivered),
	})
	if err == nil {
		t.Fatal("expected error for DELIVERED transition")
	}
	var invalid ticket.InvalidTransitionError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidTransitionError, got %T: %v", err, err)
	}
}

func TestExecute_RejectsToDo(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:     "session-1",
				Kind:   ticket.KindInteractive,
				Status: ticket.StatusInProgress,
			}, nil
		},
	}
	uc := newUC(tickets, memberRepo("acct-1"), nil, nil, nil)

	_, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "session-1",
		Status:    string(ticket.StatusToDo),
	})
	if err == nil {
		t.Fatal("expected error for TO_DO transition")
	}
	var invalid ticket.InvalidTransitionError
	if !errors.As(err, &invalid) {
		t.Fatalf("expected InvalidTransitionError, got %T: %v", err, err)
	}
}

func TestExecute_RejectsNonMember(t *testing.T) {
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:     "session-1",
				Kind:   ticket.KindInteractive,
				Status: ticket.StatusInProgress,
			}, nil
		},
	}
	uc := newUC(tickets, memberRepo("other"), nil, nil, nil)

	_, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "session-1",
		Status:    string(ticket.StatusDone),
	})
	if !errors.Is(err, ticket.ErrNotMember) {
		t.Fatalf("got %v, want ErrNotMember", err)
	}
}

func TestExecute_RejectsBusySend(t *testing.T) {
	leaseID := "lease-1"
	started := time.Now()
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:     "session-1",
				Kind:   ticket.KindInteractive,
				Status: ticket.StatusInProgress,
			}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, _ string) (*ticket.SessionState, error) {
			return &ticket.SessionState{
				CurrentSendID:        &leaseID,
				CurrentSendStartedAt: &started,
			}, nil
		},
	}
	uc := newUC(tickets, memberRepo("acct-1"), nil, nil, state)
	_, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "session-1",
		Status:    string(ticket.StatusDone),
	})
	if !errors.Is(err, ticket.ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
}

func TestExecute_DoneTeardownsEnvironment(t *testing.T) {
	var updated ticket.Ticket
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:        "session-1",
				Kind:      ticket.KindInteractive,
				Status:    ticket.StatusInProgress,
				Substatus: "IN_PROGRESS",
			}, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			updated = tk
			return nil
		},
	}
	environments := &testutil.MockEnvironmentRepository{
		GetActiveByTicketIDFn: func(_ context.Context, _ string) (*environment.Environment, error) {
			return &environment.Environment{ID: "env-1"}, nil
		},
	}
	lifecycle := &fakeLifecycle{}

	uc := newUC(tickets, memberRepo("acct-1"), environments, lifecycle, nil)
	resp, err := uc.Execute(context.Background(), transitionsession.Command{
		AccountID: "acct-1",
		TicketID:  "session-1",
		Status:    string(ticket.StatusDone),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "DONE" {
		t.Errorf("Status = %q, want DONE", resp.Status)
	}
	if updated.Status != ticket.StatusDone {
		t.Errorf("updated status = %q, want DONE", updated.Status)
	}
	if lifecycle.teardownEnvID != "env-1" {
		t.Errorf("teardown env = %q, want env-1", lifecycle.teardownEnvID)
	}
	// The provider wait belongs to the teardown worker: inline it would tie a
	// multi-minute removal to this request's deadline.
	if lifecycle.inlineTeardown != 0 {
		t.Errorf("inline teardown calls = %d, want 0", lifecycle.inlineTeardown)
	}
}
