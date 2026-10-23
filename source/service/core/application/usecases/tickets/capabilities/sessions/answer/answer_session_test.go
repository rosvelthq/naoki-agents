package answer_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	answersession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/answer"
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
func (stubLLM) ModelLimits(string) output.ModelLimits        { return output.ModelLimits{} }
func (stubLLM) PreflightModel(context.Context, string) error { return nil }

type stubSessionAgent struct{}

func (stubSessionAgent) RunTurn(context.Context, interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	return interfaces.SessionAgentTurnResult{StopReason: "DONE"}, nil
}

func newAnswerUC(
	tickets *testutil.MockTicketRepository,
	members *testutil.MockTicketMemberRepository,
	state *testutil.MockSessionStateRepository,
) *answersession.UseCase {
	if members == nil {
		members = &testutil.MockTicketMemberRepository{}
	}
	if state == nil {
		state = &testutil.MockSessionStateRepository{}
	}
	return answersession.NewUseCase(
		tickets, &testutil.MockConversationHistory{}, members, state, nil, nil, nil, stubSessionAgent{}, stubLLM{}, nil, answersession.Options{},
	)
}

func TestNewUseCase_PanicsOnNilRequired(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = answersession.NewUseCase(nil, &testutil.MockConversationHistory{}, &testutil.MockTicketMemberRepository{}, &testutil.MockSessionStateRepository{}, nil, nil, nil, stubSessionAgent{}, stubLLM{}, nil, answersession.Options{})
}

func TestExecute_RejectsWhenNoPendingAsk(t *testing.T) {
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
	}
	uc := newAnswerUC(tickets, members, state)
	_, err := uc.Execute(context.Background(), answersession.Command{AccountID: "a", TicketID: "t", Content: "yes", Model: "mock/model"})
	if !errors.Is(err, ticket.ErrNoPendingAskUser) {
		t.Fatalf("got %v, want ErrNoPendingAskUser", err)
	}
}
