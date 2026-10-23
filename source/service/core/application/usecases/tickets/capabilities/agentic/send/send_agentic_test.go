package send_test

import (
	"context"
	"errors"
	"fmt"
	"naokiagents/service/core/application/services/sessions/turngate"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/usecases/testutil"
	sendagentic "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/send"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/tickettracker"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

type stubLLM struct{}

func (stubLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (stubLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (stubLLM) ModelLimits(string) output.ModelLimits        { return output.ModelLimits{} }
func (stubLLM) PreflightModel(context.Context, string) error { return nil }

type stubPrompts struct {
	lastAgentID string
	lastJobKind string
	lastTicket  *ticket.Ticket
	fail        bool
}

func (s *stubPrompts) resolve(_ context.Context, agentID, _ string, _ []string, tk *ticket.Ticket) (string, error) {
	s.lastAgentID = agentID
	s.lastJobKind = "agentic"
	s.lastTicket = tk
	if s.fail {
		return "", errors.New("prompt resolve failed")
	}
	return "SYSTEM PROMPT", nil
}

// stubAgentTurn plays one scripted turn: a tool round and a final reply.
type stubAgentTurn struct {
	mu          sync.Mutex
	reqs        []interfaces.AgenticAgentTurnRequest
	done        chan struct{}
	providerErr error
}

func (s *stubAgentTurn) RunTurn(ctx context.Context, req interfaces.AgenticAgentTurnRequest) (interfaces.AgenticAgentTurnResult, error) {
	s.mu.Lock()
	s.reqs = append(s.reqs, req)
	s.mu.Unlock()
	defer close(s.done)
	if s.providerErr != nil {
		return interfaces.AgenticAgentTurnResult{StopReason: "PROVIDER_ERROR", ProviderErr: s.providerErr}, nil
	}
	meta := interfaces.MessageAppendMeta{
		NameByCallID:    map[string]string{"c1": "naoki_get_ticket"},
		PreviewByCallID: map[string]string{"c1": "get ticket"},
	}
	if err := req.Events.OnConversationAppend(ctx, output.LLMMessage{
		Role:      output.LLMRoleAssistant,
		ToolCalls: []output.LLMToolCall{{ID: "c1", Name: "naoki_get_ticket", Arguments: []byte(`{}`)}},
	}, meta); err != nil {
		return interfaces.AgenticAgentTurnResult{}, err
	}
	if err := req.Events.OnConversationAppend(ctx, output.LLMMessage{
		Role:    output.LLMMessageRole("tool:c1"),
		Content: `{"ok":true}`,
	}, meta); err != nil {
		return interfaces.AgenticAgentTurnResult{}, err
	}
	if err := req.Events.OnConversationAppend(ctx, output.LLMMessage{
		Role:    output.LLMRoleAssistant,
		Content: "All done.",
	}, interfaces.MessageAppendMeta{}); err != nil {
		return interfaces.AgenticAgentTurnResult{}, err
	}
	return interfaces.AgenticAgentTurnResult{StopReason: "DONE", FinalMessage: "All done."}, nil
}

type capturedBroadcast struct {
	mu        sync.Mutex
	envelopes []interfaces.BroadcastEnvelope
}

func (b *capturedBroadcast) Publish(_ context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.envelopes = append(b.envelopes, envelopes...)
	return nil
}

type persistedRow struct {
	msg ticket.Message
	id  string
}

type stubLease struct {
	mu       sync.Mutex
	held     map[string]string // threadID -> leaseID
	busyOnce bool              // if true, first acquire returns busy
	acquires int
	releases int
}

func (s *stubLease) AcquireAgenticSendLease(_ context.Context, threadID, _, leaseID string, _ time.Duration) (ticket.AgenticLeaseAcquireResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.acquires++
	if s.busyOnce && s.acquires == 1 {
		return ticket.AgenticLeaseBusy, nil
	}
	if s.held == nil {
		s.held = map[string]string{}
	}
	if _, ok := s.held[threadID]; ok {
		return ticket.AgenticLeaseBusy, nil
	}
	s.held[threadID] = leaseID
	return ticket.AgenticLeaseAcquired, nil
}

func (s *stubLease) TouchAgenticSendLease(context.Context, string, string) error { return nil }

func (s *stubLease) ReleaseAgenticSendLease(_ context.Context, threadID, leaseID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.releases++
	if s.held != nil && s.held[threadID] == leaseID {
		delete(s.held, threadID)
	}
	return nil
}

type fixture struct {
	uc        *sendagentic.UseCase
	agentTurn *stubAgentTurn
	prompts   *stubPrompts
	broadcast *capturedBroadcast
	tickets   *testutil.MockTicketRepository
	leases    *stubLease
	rows      *[]persistedRow
	notices   *[]string
	mu        *sync.Mutex
}

func newFixture(t *testing.T, ticketKind ticket.Kind) fixture {
	t.Helper()
	var (
		mu      sync.Mutex
		rows    []persistedRow
		notices []string
	)
	seq := 0
	tickets := &testutil.MockTicketRepository{
		GetThreadByIDFn: func(_ context.Context, id string) (*ticket.Thread, error) {
			if id != "th-1" {
				return nil, nil
			}
			return &ticket.Thread{ID: "th-1", TicketID: "tk-1", Type: ticket.ThreadDiscussion}, nil
		},
		GetByIDFn: func(_ context.Context, id string) (*ticket.Ticket, error) {
			if id != "tk-1" {
				return nil, nil
			}
			return &ticket.Ticket{ID: "tk-1", Kind: ticketKind, Name: "Fix login", TicketTrackerID: "tr-1", OrganizationID: "org-1"}, nil
		},
		CreateMessageFn: func(_ context.Context, m ticket.Message) (string, time.Time, error) {
			mu.Lock()
			defer mu.Unlock()
			seq++
			id := fmt.Sprintf("msg-%d", seq)
			rows = append(rows, persistedRow{msg: m, id: id})
			return id, time.Now(), nil
		},
		ListMessagesFn: func(_ context.Context, _ string, _, _ int) ([]ticket.Message, int, error) {
			mu.Lock()
			defer mu.Unlock()
			out := make([]ticket.Message, 0, len(rows))
			for _, r := range rows {
				m := r.msg
				m.ID = r.id
				out = append(out, m)
			}
			return out, len(out), nil
		},
	}
	trackers := &testutil.MockTicketTrackerRepository{
		GetByIDFn: func(_ context.Context, id string) (*tickettracker.TicketTracker, error) {
			return &tickettracker.TicketTracker{ID: id, ProjectID: "prj-1", OrganizationID: "org-1"}, nil
		},
	}
	links := &testutil.MockVCSRepositoryLinkRepository{
		ListByProjectWithRepoFn: func(_ context.Context, _ string) ([]vcs.RepositoryLinkWithRepo, error) {
			return []vcs.RepositoryLinkWithRepo{{Link: vcs.RepositoryLink{ID: "link-1"}}}, nil
		},
	}
	orgAgents := &testutil.MockOrgAgentRepository{
		ListByOrganizationFn: func(context.Context) ([]organization.Agent, error) {
			return []organization.Agent{
				{ID: "agent-1", Name: "Frontend Agent", Status: organization.AgentStatusActive},
			}, nil
		},
	}
	prompts := &stubPrompts{}
	agentTurn := &stubAgentTurn{done: make(chan struct{})}
	broadcast := &capturedBroadcast{}
	leases := &stubLease{}
	position := int64(1)
	conversationsPort := &testutil.MockConversationHistory{
		StateFn: func(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
			mu.Lock()
			defer mu.Unlock()
			for i := len(rows) - 1; i >= 0; i-- {
				if rows[i].msg.Author == ticket.AuthorUser {
					return conversations.ThreadState{OpenTurnID: rows[i].id}, nil
				}
			}
			return conversations.ThreadState{}, nil
		},
		GetFn: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
			return conversations.Message{ID: q.MessageID, Position: &position}, nil
		},
		AppendFn: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			mu.Lock()
			defer mu.Unlock()
			for _, message := range cmd.Messages {
				var event conversations.EventView
				if message.Type == conversations.TypeEvent && message.Payload.DecodeView(&event) == nil && event.Kind == conversations.EventNotice {
					notices = append(notices, event.Text)
				}
			}
			return []conversations.Message{{ID: "event-turn-ended", Position: &position, Type: cmd.Messages[0].Type}}, nil
		},
	}

	uc := sendagentic.NewUseCase(
		tickets, conversationsPort, trackers, links, orgAgents, prompts.resolve, agentTurn, leases, broadcast, stubLLM{}, nil,
		turngate.NewService(),
		sendagentic.Options{DefaultModel: "test-model"},
	)
	return fixture{uc: uc, agentTurn: agentTurn, prompts: prompts, broadcast: broadcast, tickets: tickets, leases: leases, rows: &rows, notices: &notices, mu: &mu}
}

func TestExecute_MentionRunsTurnAndPersistsReplies(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)

	resp, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID: "acc-1",
		ThreadID:  "th-1",
		Content:   "@frontend-agent what is the status?",
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if resp.AgentID != "agent-1" || resp.AgentName != "Frontend Agent" {
		t.Fatalf("resolved agent = %s (%s)", resp.AgentID, resp.AgentName)
	}
	if resp.UserMessageID == "" {
		t.Fatal("user message id missing")
	}

	select {
	case <-f.agentTurn.done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent turn did not run")
	}
	// The final persist/broadcast happens after the turn returns; poll briefly.
	deadline := time.Now().Add(2 * time.Second)
	for {
		f.mu.Lock()
		n := len(*f.rows)
		f.mu.Unlock()
		if n >= 4 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	rows := *f.rows
	if len(rows) != 4 {
		t.Fatalf("persisted %d rows, want 4 (user + tool round + tool result + final)", len(rows))
	}

	user := rows[0]
	if user.msg.Author != ticket.AuthorUser || user.msg.Significance != ticket.SignificanceTurn {
		t.Fatalf("user row = %+v", user.msg)
	}
	if user.msg.ParentMessageID != nil {
		t.Fatal("top-level mention must not have a parent")
	}

	toolRound := rows[1]
	if toolRound.msg.Author != ticket.AuthorAgent || toolRound.msg.Significance != ticket.SignificanceLoop {
		t.Fatalf("tool round row = %+v", toolRound.msg)
	}
	if toolRound.msg.AgentID == nil || *toolRound.msg.AgentID != "agent-1" {
		t.Fatalf("tool round agent id = %v", toolRound.msg.AgentID)
	}
	if toolRound.msg.ParentMessageID == nil || *toolRound.msg.ParentMessageID != user.id {
		t.Fatalf("replies must hang off the mention, got parent %v", toolRound.msg.ParentMessageID)
	}

	toolResult := rows[2]
	if toolResult.msg.Author != ticket.AuthorSystem || toolResult.msg.Significance != ticket.SignificanceLoop {
		t.Fatalf("tool result row = %+v", toolResult.msg)
	}

	final := rows[3]
	if final.msg.Author != ticket.AuthorAgent || final.msg.Significance != ticket.SignificanceTurn {
		t.Fatalf("final row = %+v", final.msg)
	}
	if final.msg.AgentID == nil || *final.msg.AgentID != "agent-1" {
		t.Fatalf("final agent id = %v", final.msg.AgentID)
	}

	// System prompt resolved for the mentioned agent with the agentic frame.
	if f.prompts.lastAgentID != "agent-1" || f.prompts.lastJobKind != "agentic" {
		t.Fatalf("prompt resolve agent=%q job=%q", f.prompts.lastAgentID, f.prompts.lastJobKind)
	}
	if f.prompts.lastTicket == nil || f.prompts.lastTicket.ID != "tk-1" {
		t.Fatalf("prompt resolve ticket = %+v", f.prompts.lastTicket)
	}

	// The turn ran with the system prompt + full thread history + triggering mention.
	req := f.agentTurn.reqs[0]
	if len(req.History) < 2 || req.History[0].Role != output.LLMRoleSystem || req.History[0].Content != "SYSTEM PROMPT" {
		t.Fatalf("history head = %+v", req.History)
	}
	last := req.History[len(req.History)-1]
	if last.Role != output.LLMRoleUser || last.Content != "@frontend-agent what is the status?" {
		t.Fatalf("history tail (mention) = %+v", last)
	}

	f.broadcast.mu.Lock()
	defer f.broadcast.mu.Unlock()
	if len(f.broadcast.envelopes) != 4 {
		t.Fatalf("broadcast %d envelopes, want 4", len(f.broadcast.envelopes))
	}
}

// A session-origin (INTERACTIVE) ticket accepts agentic mentions too: Kind is
// only the creation origin, not a capability gate.
func TestExecute_AcceptsInteractiveTicket(t *testing.T) {
	f := newFixture(t, ticket.KindInteractive)
	_, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID: "acc-1", ThreadID: "th-1", Content: "@frontend-agent hi",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestExecute_ProviderNotConfiguredRecordsNotice(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)
	f.agentTurn.providerErr = fmt.Errorf("route: %w", output.ErrLLMProviderNotConfigured)
	_, err := f.uc.Execute(context.Background(), sendagentic.Command{AccountID: "acc-1", ThreadID: "th-1", Content: "@frontend-agent hi"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-f.agentTurn.done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent turn did not run")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		f.mu.Lock()
		found := false
		for _, notice := range *f.notices {
			found = found || notice == "The model for this conversation has no key on this workspace. An admin can add one in Settings → LLM keys or choose another default in Settings → Models."
		}
		f.mu.Unlock()
		if found {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("notices = %#v", *f.notices)
}

func TestExecute_RequiresMention(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)
	_, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID: "acc-1", ThreadID: "th-1", Content: "no mention here",
	})
	if !errors.Is(err, ticket.ErrNoAgentMention) {
		t.Fatalf("err = %v, want ErrNoAgentMention", err)
	}
}

func TestExecute_UnknownAgent(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)
	_, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID: "acc-1", ThreadID: "th-1", Content: "@ghost-agent hi",
	})
	if !errors.Is(err, ticket.ErrMentionedAgentNotFound) {
		t.Fatalf("err = %v, want ErrMentionedAgentNotFound", err)
	}
}

func TestExecute_BusyWhenLeaseHeld(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)
	f.leases.busyOnce = true
	_, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID: "acc-1", ThreadID: "th-1", Content: "@frontend-agent hi",
	})
	if !errors.Is(err, ticket.ErrAgenticBusy) {
		t.Fatalf("err = %v, want ErrAgenticBusy", err)
	}
	f.mu.Lock()
	n := len(*f.rows)
	f.mu.Unlock()
	if n != 0 {
		t.Fatalf("busy must not persist mention, got %d rows", n)
	}
}

func TestExecute_PrepareFailureDoesNotPersistMention(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)
	f.prompts.fail = true
	_, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID: "acc-1", ThreadID: "th-1", Content: "@frontend-agent hi",
	})
	if err == nil {
		t.Fatal("expected prepare error")
	}
	f.mu.Lock()
	n := len(*f.rows)
	f.mu.Unlock()
	if n != 0 {
		t.Fatalf("prepare failure must not persist mention, got %d rows", n)
	}
}

func TestExecute_ReplyMentionAttachesToParent(t *testing.T) {
	f := newFixture(t, ticket.KindStandard)

	// Seed a top-level message the mention replies to.
	parentID := ""
	{
		f.mu.Lock()
		*f.rows = append(*f.rows, persistedRow{
			msg: ticket.Message{ThreadID: "th-1", Author: ticket.AuthorUser, Message: "top level", Significance: ticket.SignificanceTurn},
			id:  "msg-parent",
		})
		parentID = "msg-parent"
		f.mu.Unlock()
	}
	f.tickets.GetMessageByIDFn = func(_ context.Context, id string) (*ticket.Message, error) {
		if id != parentID {
			return nil, nil
		}
		return &ticket.Message{ID: parentID, ThreadID: "th-1", Author: ticket.AuthorUser, Message: "top level"}, nil
	}

	resp, err := f.uc.Execute(context.Background(), sendagentic.Command{
		AccountID:       "acc-1",
		ThreadID:        "th-1",
		Content:         "@frontend-agent follow up",
		ParentMessageID: &parentID,
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	_ = resp

	select {
	case <-f.agentTurn.done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent turn did not run")
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		f.mu.Lock()
		n := len(*f.rows)
		f.mu.Unlock()
		if n >= 5 || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	rows := *f.rows
	if len(rows) != 5 {
		t.Fatalf("persisted %d rows, want 5", len(rows))
	}
	for _, r := range rows[1:] {
		if r.msg.ParentMessageID == nil || *r.msg.ParentMessageID != parentID {
			t.Fatalf("row %s parent = %v, want %s", r.id, r.msg.ParentMessageID, parentID)
		}
	}
}

func TestExecute_RejectsOverQuota(t *testing.T) {
	ent := &testutil.MockEntitlementsService{
		CheckWithinQuotaFn: func(context.Context, string) error {
			return billing.LimitReached(billing.FeatureProjects, 1, 2)
		},
	}
	uc := sendagentic.NewUseCase(
		&testutil.MockTicketRepository{},
		&testutil.MockConversationHistory{},
		&testutil.MockTicketTrackerRepository{},
		&testutil.MockVCSRepositoryLinkRepository{},
		&testutil.MockOrgAgentRepository{},
		func(context.Context, string, string, []string, *ticket.Ticket) (string, error) { return "", nil },
		&stubAgentTurn{done: make(chan struct{})},
		&stubLease{},
		&capturedBroadcast{},
		stubLLM{},
		nil,
		turngate.NewService(),
		sendagentic.Options{DefaultModel: "test-model"},
	).WithEntitlements(ent)
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	_, err := uc.Execute(ctx, sendagentic.Command{AccountID: "a", ThreadID: "th", Content: "hi"})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("got %v, want ErrLimitReached", err)
	}
}
