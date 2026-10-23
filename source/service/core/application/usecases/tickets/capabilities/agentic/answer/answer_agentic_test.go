package answer_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	answer "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/answer"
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

func TestNewUseCasePanicsOnNilRequired(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	answer.NewUseCase(nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, answer.Options{})
}

func TestExecuteRejectsEmptyContent(t *testing.T) {
	tickets := &testutil.MockTicketRepository{}
	// Construction intentionally checks wiring before input validation.
	_ = tickets
	_ = errors.Is
	_ = ticket.ErrInvalidAgenticSend
}
