package ticketmove_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/services/jobdispatch"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
)

type stubJobQueue struct{}

func (stubJobQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	j.ID = "job-1"
	return j, nil
}
func (stubJobQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (stubJobQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (stubJobQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (stubJobQueue) Fail(context.Context, job.Lease, string, time.Time) error      { panic("unused") }
func (stubJobQueue) Cancel(context.Context, string) error                          { panic("unused") }
func (stubJobQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) { panic("unused") }
func (stubJobQueue) GetByID(context.Context, string) (*job.Job, error)             { panic("unused") }
func (stubJobQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (stubJobQueue) Snooze(context.Context, job.Lease, string, time.Time) error {
	panic("unused")
}
func (*stubJobQueue) UpdateMessageContent(context.Context, string, string) error     { return nil }
func (*stubJobQueue) UpdateUserMessageContent(context.Context, string, string) error { return nil }
func (*stubJobQueue) DeleteUserMessage(context.Context, string) error                { return nil }
func (*stubJobQueue) PublishMessages(context.Context, []string, time.Time) error     { return nil }

func (stubJobQueue) TouchActivityBatch(context.Context, []string) error { return nil }

func moveStatus(sm ticketmove.TicketMoveService, orgID, ticketID string, next ticket.Status) (*ticketmove.MoveResult, error) {
	return sm.Move(context.Background(), ticketID, ticket.MoveCommand{
		Status:    next,
		Substatus: string(next),
		Actor:     ticket.Actor{Kind: ticket.ActorIdentity, Name: "transition"},
		Reason:    "transition",
	})
}

func TestMove_HappyPath(t *testing.T) {
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Name:            "Task",
		Status:          ticket.StatusBacklog,
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	resp, err := moveStatus(sm, "org-1", "t-1", ticket.StatusToDo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Status != "TO_DO" {
		t.Errorf("Status = %q, want %q", resp.Status, "TO_DO")
	}
	if current.Status != ticket.StatusToDo {
		t.Errorf("persisted Status = %q, want %q", current.Status, ticket.StatusToDo)
	}
}

func TestMove_ToBlocked(t *testing.T) {
	listBlockersCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusInProgress,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
		ListBlockersFn: func(_ context.Context, ticketID string) ([]ticket.Relation, error) {
			listBlockersCalled = true
			return []ticket.Relation{
				{ID: "r-1", FromTicketID: ticketID, ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy},
				{ID: "r-2", FromTicketID: ticketID, ToTicketID: "blocker-2", Type: ticket.RelationBlockedBy},
			}, nil
		},
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	resp, err := moveStatus(sm, "org-1", "t-1", ticket.StatusBlocked)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !listBlockersCalled {
		t.Error("expected ListBlockers to be called")
	}
	if len(resp.BlockedEvents) != 2 {
		t.Fatalf("BlockedEvents len = %d, want 2", len(resp.BlockedEvents))
	}
	if resp.BlockedEvents[0].BlockerID != "blocker-1" || resp.BlockedEvents[1].BlockerID != "blocker-2" {
		t.Errorf("BlockerIDs = [%q, %q], want [blocker-1, blocker-2]",
			resp.BlockedEvents[0].BlockerID, resp.BlockedEvents[1].BlockerID)
	}
	if len(resp.UnblockedEvents) != 0 {
		t.Errorf("UnblockedEvents len = %d, want 0", len(resp.UnblockedEvents))
	}
}

func TestMove_FromBlocked(t *testing.T) {
	listBlockersCalled := false
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusBlocked,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
		ListBlockersFn: func(_ context.Context, ticketID string) ([]ticket.Relation, error) {
			listBlockersCalled = true
			return []ticket.Relation{
				{ID: "r-1", FromTicketID: ticketID, ToTicketID: "blocker-1", Type: ticket.RelationBlockedBy},
			}, nil
		},
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	resp, err := moveStatus(sm, "org-1", "t-1", ticket.StatusToDo)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !listBlockersCalled {
		t.Error("expected ListBlockers to be called")
	}
	if len(resp.UnblockedEvents) != 1 {
		t.Fatalf("UnblockedEvents len = %d, want 1", len(resp.UnblockedEvents))
	}
	if resp.UnblockedEvents[0].ResolvedBlockerID != "blocker-1" {
		t.Errorf("ResolvedBlockerID = %q, want %q", resp.UnblockedEvents[0].ResolvedBlockerID, "blocker-1")
	}
	if len(resp.BlockedEvents) != 0 {
		t.Errorf("BlockedEvents len = %d, want 0", len(resp.BlockedEvents))
	}
}

func TestMove_NoBlockingEvents(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusToDo,
			}, nil
		},
		UpdateFn: func(_ context.Context, _ ticket.Ticket) error { return nil },
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	resp, err := moveStatus(sm, "org-1", "t-1", ticket.StatusInProgress)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.BlockedEvents) != 0 {
		t.Errorf("BlockedEvents len = %d, want 0", len(resp.BlockedEvents))
	}
	if len(resp.UnblockedEvents) != 0 {
		t.Errorf("UnblockedEvents len = %d, want 0", len(resp.UnblockedEvents))
	}
}

func TestMove_Invalid(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Status:          ticket.StatusDone,
			}, nil
		},
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	_, err := moveStatus(sm, "org-1", "t-1", ticket.StatusInProgress)
	if err == nil {
		t.Fatal("expected error for invalid move, got nil")
	}
}

func TestMove_TicketNotFound(t *testing.T) {
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			return nil, nil
		},
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	_, err := moveStatus(sm, "org-1", "t-1", ticket.StatusToDo)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestMove_ToDoWithNaokiAgent_SetsQueued(t *testing.T) {
	naoki := agent.FullstackAgentID
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Name:            "Task",
		Status:          ticket.StatusBacklog,
		AssignedAgentID: &naoki,
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
	}

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	if _, err := sm.Move(context.Background(), "t-1", ticket.MoveCommand{
		Status: ticket.StatusToDo, Substatus: string(ticket.StatusToDo),
		Actor: ticket.Actor{Kind: ticket.ActorIdentity, Name: "transition"},
	}); err != nil {
		t.Fatalf("move: %v", err)
	}
	if current.Agentic == nil || *current.Agentic != ticket.AgenticQueued {
		t.Errorf("agentic = %v, want QUEUED", current.Agentic)
	}
}

func TestMove_ReenqueueEval_SetsReevaluating(t *testing.T) {
	naoki := agent.FullstackAgentID
	evaluated := ticket.AgenticEvaluated
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Name:            "Task",
		Status:          ticket.StatusToDo,
		Substatus:       string(ticket.StatusToDo),
		AssignedAgentID: &naoki,
		Agentic:         &evaluated,
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "proj-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectFn: func(_ context.Context, _ string) ([]vcs.RepositoryLink, error) {
			return []vcs.RepositoryLink{{ID: "link-1"}}, nil
		},
	}
	fq := stubJobQueue{}
	dispatch := jobdispatch.New(fq, nil)
	ticketAgents := &testutil.MockTicketAgentRepository{
		HasActiveAssignmentFn: func(context.Context, string) (bool, error) { return true, nil },
	}
	enqueueUC := ticketmove.NewEvalEnqueuer(tickets, ticketAgents, trackers, links, dispatch, true)

	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, enqueueUC, nil, dispatch, broadcastutil.NoopBroadcast)
	if _, err := sm.Move(context.Background(), "t-1", ticket.MoveCommand{
		Status: ticket.StatusToDo, Substatus: string(ticket.StatusToDo),
		Actor: ticket.Actor{Kind: ticket.ActorIdentity, Name: "transition"},
	}); err != nil {
		t.Fatalf("move: %v", err)
	}
	if current.Agentic == nil || *current.Agentic != ticket.AgenticReevaluating {
		t.Errorf("agentic = %v, want REEVALUATING", current.Agentic)
	}
}

type stubInProgressGuard struct {
	err error
}

func (g stubInProgressGuard) BeforeMoveToInProgress(context.Context, string) error {
	return g.err
}

func TestMove_InteractiveForbiddenTargets(t *testing.T) {
	cases := []struct {
		name string
		from ticket.Status
		to   ticket.Status
	}{
		{"reject todo", ticket.StatusInProgress, ticket.StatusToDo},
		{"reject delivered", ticket.StatusInProgress, ticket.StatusDelivered},
		{"reject done via ticket move", ticket.StatusInProgress, ticket.StatusDone},
		{"reject cancelled via ticket move", ticket.StatusInProgress, ticket.StatusCancelled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			current := &ticket.Ticket{
				ID:              "t-1",
				TicketTrackerID: "tracker-1",
				Kind:            ticket.KindInteractive,
				Status:          tc.from,
				Substatus:       string(tc.from),
			}
			trackers := &testutil.MockTicketTrackerRepository{
				GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
					return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
				},
			}
			tickets := &testutil.MockTicketRepository{
				GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
					cp := *current
					return &cp, nil
				},
				UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
					current = &tk
					return nil
				},
				ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
					return nil, 0, nil
				},
			}
			sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
			_, err := moveStatus(sm, "org-1", "t-1", tc.to)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !errors.Is(err, ticket.ErrPipelineNotAllowed) {
				t.Fatalf("expected ErrPipelineNotAllowed, got %v", err)
			}
			if current.Status != tc.from {
				t.Fatalf("status mutated to %q", current.Status)
			}
		})
	}
}

func TestMove_InProgressBlockedByDependencyGuard(t *testing.T) {
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Status:          ticket.StatusToDo,
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
	}
	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	sm = ticketmove.WithInProgressGuard(sm, stubInProgressGuard{err: ticketmove.ErrInvalidMove})

	_, err := sm.Move(context.Background(), "t-1", ticket.MoveCommand{
		Status:    ticket.StatusInProgress,
		Substatus: string(ticket.StatusInProgress),
		Actor:     ticket.Actor{Kind: ticket.ActorIdentity, Name: "transition"},
		Reason:    "start work",
	})
	if err == nil {
		t.Fatal("expected move error")
	}
	if current.Status != ticket.StatusToDo {
		t.Fatalf("status = %s, want TO_DO", current.Status)
	}
}

func TestMove_InProgressBotSkipsDependencyGuard(t *testing.T) {
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Status:          ticket.StatusToDo,
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
	}
	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, nil, broadcastutil.NoopBroadcast)
	sm = ticketmove.WithInProgressGuard(sm, stubInProgressGuard{err: errors.New("guard should not run for bot")})

	_, err := sm.Move(context.Background(), "t-1", ticket.MoveCommand{
		Status:    ticket.StatusInProgress,
		Substatus: string(ticket.StatusInProgress),
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: "TICKETS_EXECUTION"},
		Reason:    "execution job started",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if current.Status != ticket.StatusInProgress {
		t.Fatalf("status = %s, want IN_PROGRESS", current.Status)
	}
}

type recordingJobQueue struct {
	kinds []job.Kind
}

func (q *recordingJobQueue) Enqueue(_ context.Context, j job.Job) (job.Job, error) {
	q.kinds = append(q.kinds, j.Kind)
	j.ID = "job-1"
	return j, nil
}
func (q *recordingJobQueue) Claim(context.Context, string, []job.Kind) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (q *recordingJobQueue) ClaimCapped(context.Context, string, job.Kind, job.Caps) (job.Job, job.JobLog, error) {
	panic("unused")
}
func (q *recordingJobQueue) Complete(context.Context, job.Lease, job.LogStatus, string, json.RawMessage) error {
	panic("unused")
}
func (q *recordingJobQueue) Fail(context.Context, job.Lease, string, time.Time) error {
	panic("unused")
}
func (q *recordingJobQueue) Cancel(context.Context, string) error { panic("unused") }
func (q *recordingJobQueue) ListByKeys(context.Context, []string, bool) ([]job.Job, error) {
	panic("unused")
}
func (q *recordingJobQueue) GetByID(context.Context, string) (*job.Job, error) { panic("unused") }
func (q *recordingJobQueue) GetByIDs(context.Context, []string) (map[string]*job.Job, error) {
	return map[string]*job.Job{}, nil
}
func (q *recordingJobQueue) Snooze(context.Context, job.Lease, string, time.Time) error {
	panic("unused")
}
func (q *recordingJobQueue) TouchActivityBatch(context.Context, []string) error { return nil }

func TestMove_InteractiveCancelledEnqueuesTeardown(t *testing.T) {
	current := &ticket.Ticket{
		ID:              "t-1",
		TicketTrackerID: "tracker-1",
		Kind:            ticket.KindInteractive,
		Status:          ticket.StatusInProgress,
		Substatus:       string(ticket.StatusInProgress),
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, _ string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", OrganizationID: "org-1"}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, _ string) (*ticket.Ticket, error) {
			cp := *current
			return &cp, nil
		},
		UpdateFn: func(_ context.Context, tk ticket.Ticket) error {
			current = &tk
			return nil
		},
		ListRelationsFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Relation, int, error) {
			return nil, 0, nil
		},
	}
	fq := &recordingJobQueue{}
	dispatch := jobdispatch.New(fq, nil)
	sm := ticketmove.NewTicketMoveService(trackers, tickets, nil, nil, nil, dispatch, broadcastutil.NoopBroadcast)
	_, err := moveStatus(sm, "org-1", "t-1", ticket.StatusCancelled)
	if !errors.Is(err, ticket.ErrPipelineNotAllowed) {
		t.Fatalf("got %v, want ErrPipelineNotAllowed", err)
	}
	if len(fq.kinds) != 0 {
		t.Fatalf("kinds = %v, want none (session API owns interactive teardown)", fq.kinds)
	}
}
