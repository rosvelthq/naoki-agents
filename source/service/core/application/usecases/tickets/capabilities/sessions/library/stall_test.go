package library

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/application/services/sessionagent"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/appvars"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/web"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

type stalledModel struct {
	output.LLMClient
	err   error
	calls int
}

func (*stalledModel) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func (m *stalledModel) SendMessage(ctx context.Context, msgs []output.LLMMessage, _ []output.ToolSchema, _ output.LLMSendOptions) (output.LLMSendResponse, error) {
	m.calls++
	if m.calls == 1 {
		return output.LLMSendResponse{
			ToolCalls:    []output.LLMToolCall{{ID: "search-1", Name: "web_search", Arguments: []byte(`{"query":"test"}`)}},
			FinishReason: output.FinishToolUse,
		}, nil
	}
	if msgs[len(msgs)-1].Role != "tool:search-1" {
		return output.LLMSendResponse{}, errors.New("missing tool result")
	}
	if m.err != nil {
		return output.LLMSendResponse{}, m.err
	}
	<-ctx.Done()
	return output.LLMSendResponse{}, ctx.Err()
}

type stallSearch struct{}

func (stallSearch) Search(context.Context, output.WebSearchInput) ([]web.SearchResult, error) {
	return nil, nil
}

type stallUsage struct {
	output.LLMUsageRepository
	finalized *output.FinalizeTurnInput
	live      []llmusage.Message
}

func (u *stallUsage) StartTurn(context.Context, llmusage.Attribution) (llmusage.Turn, error) {
	return llmusage.Turn{ID: "usage-turn"}, nil
}

func (u *stallUsage) RecordMessage(_ context.Context, msg llmusage.Message) error {
	u.live = append(u.live, msg)
	return nil
}

func (u *stallUsage) FinalizeTurn(ctx context.Context, in output.FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error) {
	if err := ctx.Err(); err != nil {
		return llmusage.Turn{}, llmusage.PlateTotals{}, err
	}
	u.finalized = &in
	return llmusage.Turn{ID: in.TurnID}, llmusage.PlateTotals{}, nil
}

func TestSessionFailureAfterToolResultIsPersisted(t *testing.T) {
	for _, tc := range []struct {
		name       string
		err        error
		wallClock  time.Duration
		disconnect bool
	}{
		{name: "blocked model"},
		{name: "provider error", err: output.ErrLLMTransient},
		{name: "pricing refusal", err: appvars.ErrModelNotPriced},
		{name: "wall clock", wallClock: 150 * time.Millisecond},
		{name: "disconnected stream", disconnect: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var messages []ticket.Message
			var views []conversations.EventView
			position := int64(1)
			model := &stalledModel{err: tc.err}
			usage := &stallUsage{}
			tickets := &testutil.MockTicketRepository{CreateMessageFn: func(_ context.Context, msg ticket.Message) (string, time.Time, error) {
				messages = append(messages, msg)
				return fmt.Sprintf("msg-%d", len(messages)), time.Now(), nil
			}}
			history := &testutil.MockConversationHistory{
				StateFn: func(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
					return conversations.ThreadState{OpenTurnID: "user-turn"}, nil
				},
				GetFn: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
					return conversations.Message{ID: q.MessageID, Position: &position}, nil
				},
				AppendFn: func(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error) {
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					var view conversations.EventView
					if err := cmd.Messages[0].Payload.DecodeView(&view); err != nil {
						return nil, err
					}
					views = append(views, view)
					return []conversations.Message{{ID: "event", Position: &position}}, nil
				},
			}
			wallClock := time.Hour
			callTimeout := 100 * time.Millisecond
			if tc.wallClock > 0 {
				wallClock = tc.wallClock
				callTimeout = time.Second
			}
			loop := agentloop.TrackUsage(hatsu.New(hatsu.Config{
				MaxWallClock: wallClock, ModelCallTimeout: callTimeout,
			}, nil), usage, nil, nil)
			agent := sessionagent.NewService(sessionagent.Deps{
				Tickets: tickets, Trackers: &testutil.MockTicketTrackerRepository{},
				Links: &testutil.MockVCSRepositoryLinkRepository{}, Loop: loop, WebSearch: stallSearch{},
			})
			released := make(chan struct{})
			r := Runtime{Tickets: tickets, Conversations: history,
				SessionState: &testutil.MockSessionStateRepository{ReleaseSendLeaseFn: func(context.Context, string, string) error {
					close(released)
					return nil
				}}, SessionAgent: agent, LLM: model}
			prepared := PreparedRun{OrgID: "org", ProjectID: "project", ChatThreadID: "thread",
				Ticket: &ticket.Ticket{ID: "ticket"}, Model: "test/model"}
			// Request completion must not cancel the detached turn. The model's
			// own deadline, rather than the hour-long session budget, ends it.
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			done := make(chan struct{})
			go func() {
				r.StreamAgentRun(ctx, TurnInput{TicketID: "ticket"}, "lease", prepared)(func(StreamEvent) bool { return !tc.disconnect })
				close(done)
			}()
			select {
			case <-released:
			case <-time.After(time.Second):
				t.Fatal("turn did not release its lease")
			}
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("turn did not finish within the model deadline")
			}
			if model.calls != 2 || len(messages) != 2 || messages[1].Kind != ticket.MessageKindToolResult {
				t.Fatalf("calls=%d, persisted messages=%+v", model.calls, messages)
			}
			stopReason := "PROVIDER_ERROR"
			if tc.wallClock > 0 {
				stopReason = "BUDGET_WALL_CLOCK"
			}
			if len(views) != 2 || views[0].Kind != conversations.EventNotice || views[0].Text == "" ||
				views[1].Kind != conversations.EventTurnEnded || views[1].Status != conversations.TurnFailed || views[1].StopReason != stopReason {
				t.Fatalf("persisted events = %+v", views)
			}
			if errors.Is(tc.err, appvars.ErrModelNotPriced) && !strings.Contains(views[0].Text, "request was not sent") {
				t.Fatalf("pricing notice = %q", views[0].Text)
			}
			if usage.finalized == nil || usage.finalized.Patch.StopReason != stopReason || usage.finalized.Patch.IterationCount != 2 {
				t.Fatalf("usage turn was not completed: %+v", usage.finalized)
			}
			if len(usage.live) != 2 || usage.live[1].Error != llmusage.MessageErrorFailed {
				t.Fatalf("usage iterations = %+v", usage.live)
			}
		})
	}
}
