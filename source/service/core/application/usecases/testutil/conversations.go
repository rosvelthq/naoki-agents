package testutil

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

type MockConversationHistory struct {
	TailFn   func(context.Context, conversations.Tail) ([]conversations.Message, error)
	BuildFn  func(context.Context, []conversations.Message, interfaces.HistoryOptions) ([]output.LLMMessage, error)
	ListFn   func(context.Context, conversations.List) (conversations.Page, error)
	StateFn  func(context.Context, conversations.GetThread) (conversations.ThreadState, error)
	GetFn    func(context.Context, conversations.GetMessage) (conversations.Message, error)
	AppendFn func(context.Context, conversations.Append) ([]conversations.Message, error)
	RepairFn func([]output.LLMMessage) []output.LLMMessage
	LatestFn func(context.Context, conversations.LatestEvents) (map[string]conversations.Message, error)
}

func (m *MockConversationHistory) LatestEvents(ctx context.Context, query conversations.LatestEvents) (map[string]conversations.Message, error) {
	if m != nil && m.LatestFn != nil {
		return m.LatestFn(ctx, query)
	}
	return map[string]conversations.Message{}, nil
}

func (m *MockConversationHistory) RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage {
	if m != nil && m.RepairFn != nil {
		return m.RepairFn(messages)
	}
	return messages
}

// BuildLLMHistory delegates to BuildFn. Tests that need the real builder set
// it to history.Build (a _test.go file may import the concrete service).
func (m *MockConversationHistory) BuildLLMHistory(ctx context.Context, rows []conversations.Message, opts interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	if m != nil && m.BuildFn != nil {
		return m.BuildFn(ctx, rows, opts)
	}
	return nil, nil
}

func (m *MockConversationHistory) Tail(ctx context.Context, query conversations.Tail) ([]conversations.Message, error) {
	if m != nil && m.TailFn != nil {
		return m.TailFn(ctx, query)
	}
	return nil, nil
}

func (m *MockConversationHistory) List(ctx context.Context, query conversations.List) (conversations.Page, error) {
	if m != nil && m.ListFn != nil {
		return m.ListFn(ctx, query)
	}
	return conversations.Page{}, nil
}

func (m *MockConversationHistory) ThreadState(ctx context.Context, query conversations.GetThread) (conversations.ThreadState, error) {
	if m != nil && m.StateFn != nil {
		return m.StateFn(ctx, query)
	}
	return conversations.ThreadState{}, nil
}

func (m *MockConversationHistory) GetMessage(ctx context.Context, query conversations.GetMessage) (conversations.Message, error) {
	if m != nil && m.GetFn != nil {
		return m.GetFn(ctx, query)
	}
	return conversations.Message{}, conversations.ErrNotFound
}

func (m *MockConversationHistory) Append(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error) {
	if m != nil && m.AppendFn != nil {
		return m.AppendFn(ctx, cmd)
	}
	return nil, nil
}
