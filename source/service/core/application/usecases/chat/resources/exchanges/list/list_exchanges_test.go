package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	listexchanges "naokiagents/service/core/application/usecases/chat/resources/exchanges/list"
	"naokiagents/service/core/ports/output"
)

type fakeReader struct {
	exchanges      []output.LLMExchange
	err            error
	organizationID string
	threadID       string
	limit          int
}

func (f *fakeReader) ListExchangesByThread(_ context.Context, organizationID, threadID string, limit int) ([]output.LLMExchange, error) {
	f.organizationID = organizationID
	f.threadID = threadID
	f.limit = limit
	return f.exchanges, f.err
}

func TestListExchanges_MapsExchange(t *testing.T) {
	startedAt := time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC)
	reader := &fakeReader{exchanges: []output.LLMExchange{{
		OrganizationID:   "org-1",
		ThreadID:         "thread-1",
		TurnID:           "turn-1",
		Iteration:        2,
		RequestedModel:   "requested",
		ServedModel:      "served",
		ReasoningLevel:   "high",
		SystemPrompt:     "system prompt",
		ToolNames:        []string{"one", "two"},
		MessageCount:     3,
		RequestBytes:     4,
		Content:          "content",
		ReasoningContent: "reasoning",
		FinishReason:     "stop",
		ToolCallNames:    []string{"tool"},
		PromptTokens:     5,
		CompletionTokens: 6,
		TotalTokens:      11,
		LLMElapsed:       1234*time.Millisecond + 567*time.Microsecond,
		Error:            "provider error",
		StartedAt:        startedAt,
	}}}

	resp, err := listexchanges.NewUseCase(reader).Execute(context.Background(), listexchanges.Command{
		OrganizationID: "org-1", ThreadID: "thread-1", Limit: 25,
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if reader.organizationID != "org-1" || reader.threadID != "thread-1" || reader.limit != 25 {
		t.Fatalf("reader got org=%q thread=%q limit=%d", reader.organizationID, reader.threadID, reader.limit)
	}

	want := listexchanges.ExchangeItem{
		ThreadID: "thread-1", TurnID: "turn-1", Iteration: 2,
		RequestedModel: "requested", ServedModel: "served", ReasoningLevel: "high",
		SystemPrompt: "system prompt", ToolNames: []string{"one", "two"},
		MessageCount: 3, RequestBytes: 4, Content: "content", ReasoningContent: "reasoning",
		FinishReason: "stop", ToolCallNames: []string{"tool"},
		PromptTokens: 5, CompletionTokens: 6, TotalTokens: 11, LLMElapsedMS: 1234,
		Error: "provider error", StartedAt: startedAt,
	}
	if len(resp.Items) != 1 || !equalExchangeItem(resp.Items[0], want) {
		t.Fatalf("items = %+v, want %+v", resp.Items, want)
	}
}

func TestListExchanges_ReaderErrorIsWrapped(t *testing.T) {
	wantErr := errors.New("reader failed")
	_, err := listexchanges.NewUseCase(&fakeReader{err: wantErr}).Execute(context.Background(), listexchanges.Command{})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want wrapped %v", err, wantErr)
	}
}

func TestListExchanges_PassesLimitThrough(t *testing.T) {
	for _, limit := range []int{0, 1_000_000} {
		t.Run("limit", func(t *testing.T) {
			reader := &fakeReader{}
			_, err := listexchanges.NewUseCase(reader).Execute(context.Background(), listexchanges.Command{Limit: limit})
			if err != nil {
				t.Fatalf("Execute: %v", err)
			}
			if reader.limit != limit {
				t.Fatalf("limit = %d, want %d", reader.limit, limit)
			}
		})
	}
}

func equalExchangeItem(got, want listexchanges.ExchangeItem) bool {
	if got.ThreadID != want.ThreadID || got.TurnID != want.TurnID || got.Iteration != want.Iteration ||
		got.RequestedModel != want.RequestedModel || got.ServedModel != want.ServedModel ||
		got.ReasoningLevel != want.ReasoningLevel || got.SystemPrompt != want.SystemPrompt ||
		got.MessageCount != want.MessageCount || got.RequestBytes != want.RequestBytes || got.Content != want.Content ||
		got.ReasoningContent != want.ReasoningContent || got.FinishReason != want.FinishReason ||
		got.PromptTokens != want.PromptTokens || got.CompletionTokens != want.CompletionTokens ||
		got.TotalTokens != want.TotalTokens || got.LLMElapsedMS != want.LLMElapsedMS || got.Error != want.Error ||
		!got.StartedAt.Equal(want.StartedAt) || len(got.ToolNames) != len(want.ToolNames) || len(got.ToolCallNames) != len(want.ToolCallNames) {
		return false
	}
	for i := range got.ToolNames {
		if got.ToolNames[i] != want.ToolNames[i] {
			return false
		}
	}
	for i := range got.ToolCallNames {
		if got.ToolCallNames[i] != want.ToolCallNames[i] {
			return false
		}
	}
	return true
}
