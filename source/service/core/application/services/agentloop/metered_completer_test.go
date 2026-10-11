package agentloop_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

type completeClient struct {
	result output.LLMCompleteResult
	err    error
}

func (c completeClient) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return c.result, c.err
}

func (completeClient) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}

func (completeClient) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func TestMeteredCompleter_RecordsOneTurnAndReturnsCompletion(t *testing.T) {
	repo := &fakeUsageRepo{}
	completer := agentloop.NewMeteredCompleter(repo, nil, nil)
	client := completeClient{result: output.LLMCompleteResult{
		Content: "completed",
		Usage:   output.LLMTokenUsage{Model: "model-1", PromptTokens: 3, CompletionTokens: 5, TotalTokens: 8},
	}}
	attr := llmusage.Attribution{
		OrganizationID: "org-1", ProjectID: "project-1", AccountID: "account-1",
		TurnKind: "single_turn", PlateKind: llmusage.PlateTicket, PlateID: "ticket-1", JobID: "job-1",
	}

	got, err := completer.Complete(context.Background(), client, attr, []output.LLMMessage{{Role: output.LLMRoleUser, Content: "hello"}}, output.LLMCompleteOptions{Model: "model-1"})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if got.Content != "completed" || got.Usage.TotalTokens != 8 {
		t.Fatalf("result = %+v", got)
	}
	if len(repo.msgs) != 1 {
		t.Fatalf("messages = %+v, want one", repo.msgs)
	}
	msg := repo.msgs[0]
	if msg.Iteration != 1 || msg.PromptTokens != 3 || msg.CompletionTokens != 5 || msg.TotalTokens != 8 {
		t.Fatalf("message = %+v", msg)
	}
	if len(repo.turns) < 2 {
		t.Fatalf("turns = %+v", repo.turns)
	}
	turn := repo.turns[len(repo.turns)-1]
	if turn.TurnKind != attr.TurnKind || turn.PlateKind != attr.PlateKind || turn.PlateID != attr.PlateID || turn.IterationCount != 1 || turn.TotalTokens != 8 {
		t.Fatalf("turn = %+v", turn)
	}
}

func TestMeteredCompleter_RecordsFailedCompletion(t *testing.T) {
	repo := &fakeUsageRepo{}
	completer := agentloop.NewMeteredCompleter(repo, nil, nil)
	wantErr := errors.New("provider unavailable")
	client := completeClient{result: output.LLMCompleteResult{Content: "partial", Usage: output.LLMTokenUsage{TotalTokens: 2}}, err: wantErr}

	got, err := completer.Complete(context.Background(), client, llmusage.Attribution{TurnKind: "single_turn"}, nil, output.LLMCompleteOptions{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("error = %v, want %v", err, wantErr)
	}
	if got.Content != "partial" {
		t.Fatalf("content = %q", got.Content)
	}
	if len(repo.msgs) != 1 || repo.msgs[0].Error != llmusage.MessageErrorFailed {
		t.Fatalf("failed message = %+v", repo.msgs)
	}
	turn := repo.turns[len(repo.turns)-1]
	if turn.StopReason != string(agentloop.StopProviderError) || turn.IterationCount != 1 || turn.TotalTokens != 2 {
		t.Fatalf("failed turn = %+v", turn)
	}
}
