package send_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	sendsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type stubLLM struct{}

func (stubLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (stubLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (stubLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (stubLLM) PreflightModel(string) error           { return nil }

type stubSessionAgent struct{}

func (stubSessionAgent) RunTurn(context.Context, interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	return interfaces.SessionAgentTurnResult{StopReason: "DONE"}, nil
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
		tickets, members, state, nil, nil, nil, stubSessionAgent{}, stubLLM{}, sendsession.Options{},
	)
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = sendsession.NewUseCase(nil, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, nil, nil, nil, stubSessionAgent{}, stubLLM{}, sendsession.Options{})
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

func TestExecute_RejectsNonInteractive(t *testing.T) {
	t.Parallel()
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindStandard, Status: ticket.StatusInProgress}, nil
		},
	}
	uc := newSendUC(tickets, nil, nil)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrNotInteractive) {
		t.Fatalf("got %v", err)
	}
}

func TestExecute_RejectsNonMember(t *testing.T) {
	t.Parallel()
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
	}
	members := &testutil.MockTicketMemberRepository{
		ListAccountIDsByTicketIDFn: func(ctx context.Context, ticketID string) ([]string, error) {
			return []string{"other"}, nil
		},
	}
	uc := newSendUC(tickets, members, nil)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrNotMember) {
		t.Fatalf("got %v", err)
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
	toolName := "naoki_ask_user"
	tickets := &testutil.MockTicketRepository{
		GetByIDFn: func(ctx context.Context, id string) (*ticket.Ticket, error) {
			return &ticket.Ticket{ID: id, Kind: ticket.KindInteractive, Status: ticket.StatusInProgress}, nil
		},
		ListMessagesFn: func(ctx context.Context, threadID string, offset, limit int) ([]ticket.Message, int, error) {
			return []ticket.Message{{
				ID:     "m1",
				Kind:   ticket.MessageKindAssistant,
				Author: ticket.AuthorAgent,
				ToolCalls: []ticket.MessageToolCall{{
					ToolCallID: callID,
					Name:       toolName,
					Arguments:  `{"question":"Ship it?","kind":"confirm"}`,
				}},
			}}, 1, nil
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
	}
	uc := newSendUC(tickets, members, state)
	_, err := uc.Execute(context.Background(), sendsession.Command{AccountID: "a", TicketID: "t", Content: "hi", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrSessionAwaitingUser) {
		t.Fatalf("got %v, want ErrSessionAwaitingUser", err)
	}
}
