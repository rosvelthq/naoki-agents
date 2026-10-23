package send_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/usecases/testutil"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	sendsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/ticket"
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

type stubSessionAgent struct{}

func (stubSessionAgent) RunTurn(context.Context, interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	return interfaces.SessionAgentTurnResult{StopReason: "DONE"}, nil
}

type providerErrorSessionAgent struct{}

func (providerErrorSessionAgent) RunTurn(context.Context, interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	return interfaces.SessionAgentTurnResult{StopReason: "PROVIDER_ERROR", ProviderErr: fmt.Errorf("route: %w", output.ErrLLMProviderNotConfigured)}, nil
}

func newSendUC(
	tickets *testutil.MockTicketRepository,
	members *testutil.MockTicketMemberRepository,
	state *testutil.MockSessionStateRepository,
) *sendsession.UseCase {
	if members == nil {
		members = &testutil.MockTicketMemberRepository{}
	}
	if state == nil {
		state = &testutil.MockSessionStateRepository{}
	}
	return sendsession.NewUseCase(
		tickets, &testutil.MockConversationHistory{}, members, state, nil, nil, nil, stubSessionAgent{}, stubLLM{}, nil, sendsession.Options{},
	)
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = sendsession.NewUseCase(nil, &testutil.MockConversationHistory{}, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, nil, nil, nil, stubSessionAgent{}, stubLLM{}, nil, sendsession.Options{})
}

func TestExecute_RejectsEmptyContent(t *testing.T) {
	t.Parallel()
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
	}
	uc := newSendUC(tickets, nil, nil)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "  ", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrInvalidSession) {
		t.Fatalf("got %v, want ErrInvalidSession", err)
	}
}

// A standard (agentic-origin) ticket is accepted into the session path: it
// provisions lazily and proceeds past the kind gate. Kind no longer blocks. We
// stop it at a busy lease to keep the test synchronous.
func TestExecute_AcceptsStandardTicket(t *testing.T) {
	t.Parallel()
	chatID := "thread-CHAT"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindStandard, Status: ticket.StatusInProgress}, nil
		},
		ListMessagesFn: func(context.Context, string, int, int) ([]ticket.Message, int, error) {
			return nil, 0, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: ticketID, ChatThreadID: &chatID}, nil
		},
		AcquireSendLeaseFn: func(context.Context, string, string, string, time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			return ticket.SessionLeaseBusy, nil
		},
	}
	uc := newSendUC(tickets, nil, state)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrBusy) {
		t.Fatalf("got %v, want ErrBusy (reached lease stage)", err)
	}
}

// Sending makes the caller a participant: the session path adds them as a
// member regardless of prior membership. Stopped at a busy lease, but Add runs
// during load, before the lease is acquired.
func TestExecute_AddsSenderAsMember(t *testing.T) {
	t.Parallel()
	chatID := "thread-CHAT"
	added := ""
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
		ListMessagesFn: func(context.Context, string, int, int) ([]ticket.Message, int, error) {
			return nil, 0, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		AddFn: func(_ context.Context, _, accountID string) error { added = accountID; return nil },
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(_ context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: ticketID, ChatThreadID: &chatID}, nil
		},
		AcquireSendLeaseFn: func(context.Context, string, string, string, time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			return ticket.SessionLeaseBusy, nil
		},
	}
	uc := newSendUC(tickets, members, state)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
	if added != "a" {
		t.Fatalf("sender added as member = %q, want %q", added, "a")
	}
}

func TestExecute_BusyLease(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
		ListMessagesFn: func(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
			return nil, 0, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(ctx context.Context, ticketID string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(ctx context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: ticketID, ChatThreadID: &chatID}, nil
		},
		AcquireSendLeaseFn: func(ctx context.Context, ticketID, accountID, leaseID string, timeout time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			return ticket.SessionLeaseBusy, nil
		},
	}
	uc := newSendUC(tickets, members, state)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrBusy) {
		t.Fatalf("got %v", err)
	}
}

func TestExecute_RejectsWhenAwaitingAskUser(t *testing.T) {
	t.Parallel()
	chatID := "thread-chat"
	callID := "ask-1"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, OrganizationID: "org-1", Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
	}
	payload, err := conversations.NewPayload(conversations.AssistantView{Calls: []conversations.CallView{{
		ID: callID, Name: conversations.AskToolName, Interaction: &conversations.Interaction{Kind: "confirm", Question: "Ship it?"},
	}}}, conversations.AssistantLLM{Calls: []conversations.CallLLM{{ID: callID, Arguments: []byte(`{"question":"Ship it?"}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	history := &testutil.MockConversationHistory{TailFn: func(context.Context, conversations.Tail) ([]conversations.Message, error) {
		return []conversations.Message{{ID: "m1", Type: conversations.TypeAssistant, Payload: payload}}, nil
	}}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(ctx context.Context, ticketID string) ([]string, error) {
			return []string{"a"}, nil
		},
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(ctx context.Context, ticketID string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: ticketID, ChatThreadID: &chatID}, nil
		},
	}
	uc := sendsession.NewUseCase(tickets, history, members, state, nil, nil, nil, stubSessionAgent{}, stubLLM{}, nil, sendsession.Options{})
	_, err = uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrSessionAwaitingUser) {
		t.Fatalf("got %v, want ErrSessionAwaitingUser", err)
	}
}

func TestExecute_RejectsOverQuota(t *testing.T) {
	t.Parallel()
	ent := &testutil.MockEntitlementsService{
		CheckWithinQuotaFn: func(context.Context, string) error {
			return billing.LimitReached(billing.FeatureProjects, 1, 2)
		},
	}
	uc := newSendUC(&testutil.MockTicketRepository{}, nil, nil).WithEntitlements(ent)
	ctx := currentorganization.WithContextOrganizationID(context.Background(), "org-1")
	_, err := uc.Execute(ctx, sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("got %v, want ErrLimitReached", err)
	}
}

func TestExecute_ProviderNotConfiguredRecordsNotice(t *testing.T) {
	chatID := "thread-1"
	position := int64(1)
	var notices []string
	history := &testutil.MockConversationHistory{
		StateFn: func(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
			return conversations.ThreadState{OpenTurnID: "turn-1"}, nil
		},
		GetFn: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
			return conversations.Message{ID: q.MessageID, Position: &position}, nil
		},
		AppendFn: func(_ context.Context, cmd conversations.Append) ([]conversations.Message, error) {
			for _, message := range cmd.Messages {
				var event conversations.EventView
				if message.Type == conversations.TypeEvent && message.Payload.DecodeView(&event) == nil && event.Kind == conversations.EventNotice {
					notices = append(notices, event.Text)
				}
			}
			return []conversations.Message{{ID: "event", Position: &position}}, nil
		},
	}
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(context.Context, string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: "ticket-1", OrganizationID: "org-1", Kind: ticket.KindInteractive}, nil
		},
		CreateMessageFn: func(context.Context, ticket.Message) (string, time.Time, error) { return "message-1", time.Now(), nil },
	}
	state := &testutil.MockSessionStateRepository{
		GetByTicketIDFn: func(context.Context, string) (*ticket.SessionState, error) {
			return &ticket.SessionState{TicketID: "ticket-1", ChatThreadID: &chatID}, nil
		},
		AcquireSendLeaseFn: func(context.Context, string, string, string, time.Duration) (ticket.SessionLeaseAcquireResult, error) {
			return ticket.SessionLeaseAcquired, nil
		},
	}
	uc := sendsession.NewUseCase(tickets, history, &testutil.MockTicketMemberRepository{}, state, nil, nil, nil, providerErrorSessionAgent{}, stubLLM{}, nil, sendsession.Options{})
	resp, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "account-1", TicketID: "ticket-1", Content: "hello", Model: "gemini/model"})
	if err != nil {
		t.Fatal(err)
	}
	sessionlib.Drain(resp.Events)
	if len(notices) != 1 || notices[0] != "The model for this conversation has no key on this workspace. An admin can add one in Settings → LLM keys or choose another default in Settings → Models." {
		t.Fatalf("notices = %#v", notices)
	}
}
