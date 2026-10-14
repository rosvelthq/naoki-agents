package fork_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/execbranch"
	"naokiagents/service/core/application/usecases/testutil"
	forksession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/fork"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

const (
	originID = "0190a000-0000-7000-8000-000000000001"
	newID    = "0190a000-0000-7000-8000-000000000002"
	chatID   = "0190a000-0000-7000-8000-000000000003"
	childID  = "0190a000-0000-7000-8000-000000000004"
	turnID   = "0190a000-0000-7000-8000-000000000005"
	account  = "0190a000-0000-7000-8000-000000000006"
	sha      = "902c910bfeb553777a4a98bb19ac7368c323de65"
)

type turnResolver struct {
	turn  interfaces.SessionFinishedTurn
	err   error
	calls int
}

func (r *turnResolver) ResolveFinishedTurn(context.Context, string, string, string) (interfaces.SessionFinishedTurn, error) {
	r.calls++
	return r.turn, r.err
}

type conversationStub struct {
	fork     conversations.ForkThread
	archived []string
}

func (s *conversationStub) ForkThread(_ context.Context, cmd conversations.ForkThread) (conversations.Thread, error) {
	s.fork = cmd
	parent, at := cmd.ThreadID, cmd.AtPosition
	return conversations.Thread{ID: childID, Type: conversations.ThreadChat, TicketID: cmd.TargetTicketID, ForkedFromThreadID: &parent, ForkedAtPosition: &at}, nil
}

func (s *conversationStub) UpdateThread(_ context.Context, cmd conversations.UpdateThread) (conversations.Thread, error) {
	if cmd.Archived != nil && *cmd.Archived {
		s.archived = append(s.archived, cmd.ThreadID)
	}
	return conversations.Thread{ID: cmd.ThreadID}, nil
}

type fixture struct {
	uc          *forksession.UseCase
	tickets     *testutil.MockTicketRepository
	state       *testutil.MockSessionStateRepository
	turns       *turnResolver
	conv        *conversationStub
	provider    *testutil.MockVCSProvider
	created     ticket.Ticket
	relation    ticket.Relation
	deleted     []string
	branchCalls int
	branchErr   error
	ensureErr   error
	busy        bool
	originName  string
}

func newFixture() *fixture {
	f := &fixture{
		turns:      &turnResolver{turn: interfaces.SessionFinishedTurn{Position: 9, HeadSHA: sha}},
		conv:       &conversationStub{},
		originName: "Original",
	}
	f.tickets = &testutil.MockTicketRepository{
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id != originID {
				return nil, nil
			}
			return &ticket.Ticket{ID: originID, OrganizationID: "org-1", TicketTrackerID: "tracker-1", Kind: ticket.KindInteractive, Status: ticket.StatusInProgress, Name: f.originName}, nil
		},
		CreateFn: func(_ context.Context, got ticket.Ticket) (string, error) {
			f.created = got
			return newID, nil
		},
		AddRelationFn: func(_ context.Context, got ticket.Relation) (string, error) {
			f.relation = got
			return "relation-1", nil
		},
		DeleteFn: func(_ context.Context, id string) error {
			f.deleted = append(f.deleted, id)
			return nil
		},
		ListThreadsFn: func(_ context.Context, id string, _, _ int) ([]ticket.Thread, int, error) {
			if id == originID {
				return []ticket.Thread{{ID: chatID, TicketID: originID, Type: ticket.ThreadChat}}, 1, nil
			}
			return nil, 0, nil
		},
	}
	f.state = &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, id string) (*ticket.SessionState, error) {
			chat := chatID
			return &ticket.SessionState{TicketID: id, ChatThreadID: &chat}, nil
		},
		AcquireSendLeaseFn: func(context.Context, string, string, string, time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			if f.busy {
				return ticket.SessionLeaseBusy, nil
			}
			return ticket.SessionLeaseAcquired, nil
		},
		EnsureFn: func(_ context.Context, ticketID, threadID string) error {
			if ticketID == originID && threadID == chatID {
				return nil
			}
			if ticketID != newID || threadID != childID {
				return fmt.Errorf("unexpected Ensure(%s, %s)", ticketID, threadID)
			}
			return f.ensureErr
		},
	}
	f.provider = &testutil.MockVCSProvider{CreateBranchFn: func(_ context.Context, owner, repo, branch, from string) error {
		f.branchCalls++
		if owner != "acme" || repo != "app" || branch != execbranch.Name(newID) || from != sha {
			return fmt.Errorf("unexpected branch request %s/%s %s %s", owner, repo, branch, from)
		}
		return f.branchErr
	}}
	f.uc = forksession.NewUseCase(
		&testutil.MockTicketTrackerRepository{GetByIDFn: func(context.Context, string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: "tracker-1", ProjectID: "project-1"}, nil
		}},
		f.tickets,
		&testutil.MockTicketMemberRepository{},
		f.state,
		f.conv,
		f.turns,
		&testutil.MockVCSRepositoryLinkRepository{ListByProjectWithRepoFn: func(context.Context, string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Repository: vcs.Repository{FullName: "acme/app", InstallationRID: "42"}}}, nil
		}},
		&testutil.MockVCSInstallationRepository{},
		&testutil.MockVCSProviderRegistry{ForInstallationFn: func(context.Context, string) (output.VCSProvider, error) { return f.provider, nil }},
		broadcastutil.NoopBroadcast,
		forksession.Options{},
	)
	return f
}

func (f *fixture) execute() (forksession.Response, error) {
	return f.uc.Execute(context.Background(), forksession.Command{AccountID: account, TicketID: originID, ThreadID: chatID, TurnID: turnID})
}

func TestExecuteSuccessCreatesSessionLineageAndBranch(t *testing.T) {
	f := newFixture()
	resp, err := f.execute()
	if err != nil {
		t.Fatal(err)
	}
	if resp.TicketID != newID || resp.ChatThreadID != childID || resp.Name != "Original (fork)" || resp.Branch != execbranch.Name(newID) || resp.HeadSHA != sha {
		t.Fatalf("response = %+v", resp)
	}
	if f.created.Kind != ticket.KindInteractive || f.created.Status != ticket.StatusInProgress || f.created.TicketTrackerID != "tracker-1" {
		t.Fatalf("created = %+v", f.created)
	}
	if f.conv.fork.TargetTicketID == nil || *f.conv.fork.TargetTicketID != newID || f.conv.fork.AtPosition != 9 {
		t.Fatalf("fork = %+v", f.conv.fork)
	}
	if f.relation.Type != ticket.RelationForkedFrom || f.relation.FromTicketID != newID || f.relation.ToTicketID != originID || f.relation.TurnID != turnID {
		t.Fatalf("relation = %+v", f.relation)
	}
	if f.branchCalls != 1 {
		t.Fatalf("branch calls = %d, want 1", f.branchCalls)
	}
}

func TestExecuteRepositoryRejectsCheckpoint(t *testing.T) {
	f := newFixture()
	f.branchErr = errors.New("422 object does not exist")
	resp, err := f.execute()
	if err != nil {
		t.Fatal(err)
	}
	if resp.HeadSHA != "" || f.branchCalls != 1 {
		t.Fatalf("response = %+v, branch calls = %d", resp, f.branchCalls)
	}
}

func TestExecuteTruncatesForkNameByRunes(t *testing.T) {
	f := newFixture()
	f.originName = strings.Repeat("日", 250)
	resp, err := f.execute()
	if err != nil {
		t.Fatal(err)
	}
	if got := len([]rune(resp.Name)); got != 200 {
		t.Fatalf("name length = %d, want 200", got)
	}
	if !strings.HasSuffix(resp.Name, " (fork)") {
		t.Fatalf("name = %q, want fork suffix", resp.Name)
	}
}

func TestExecuteWithoutCheckpointUsesDefaultBranch(t *testing.T) {
	f := newFixture()
	f.turns.turn.HeadSHA = ""
	resp, err := f.execute()
	if err != nil {
		t.Fatal(err)
	}
	if resp.HeadSHA != "" || f.branchCalls != 0 {
		t.Fatalf("response = %+v, branch calls = %d", resp, f.branchCalls)
	}
}

func TestExecuteTurnNotFinished(t *testing.T) {
	f := newFixture()
	f.turns.err = rewindsession.ErrTurnNotFinished
	if _, err := f.execute(); !errors.Is(err, rewindsession.ErrTurnNotFinished) {
		t.Fatalf("err = %v", err)
	}
	if f.created.ID != "" {
		t.Fatal("ticket must not be created")
	}
}

func TestExecuteBusy(t *testing.T) {
	f := newFixture()
	f.busy = true
	if _, err := f.execute(); !errors.Is(err, ticket.ErrBusy) {
		t.Fatalf("err = %v", err)
	}
	if f.turns.calls != 0 {
		t.Fatal("busy session must not resolve the turn")
	}
}

func TestExecuteDBFailureDeletesPartialSession(t *testing.T) {
	f := newFixture()
	f.ensureErr = errors.New("database unavailable")
	if _, err := f.execute(); err == nil {
		t.Fatal("expected error")
	}
	if len(f.deleted) != 1 || f.deleted[0] != newID {
		t.Fatalf("deleted = %v", f.deleted)
	}
	if len(f.conv.archived) != 1 || f.conv.archived[0] != childID {
		t.Fatalf("archived = %v", f.conv.archived)
	}
	if f.branchCalls != 0 {
		t.Fatal("branch creation must happen only after DB work succeeds")
	}
}
