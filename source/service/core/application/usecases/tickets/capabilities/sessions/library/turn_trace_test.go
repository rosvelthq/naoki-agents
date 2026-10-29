package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/messageid"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

// All port calls rendezvous with the same receiver as the unbuffered SSE
// channel. The receiver finishes recording an event before accepting the next
// port call, preserving causal order without relying on goroutine scheduling.
type turnTrace struct {
	entries chan string
}

func (tr turnTrace) add(format string, args ...any) { tr.entries <- fmt.Sprintf(format, args...) }

type turnTraceBroadcast struct{ trace turnTrace }

func (b turnTraceBroadcast) Publish(_ context.Context, envelopes ...interfaces.BroadcastEnvelope) error {
	for _, envelope := range envelopes {
		var data struct {
			MessageID string `json:"message_id"`
		}
		if err := json.Unmarshal(envelope.Data(), &data); err != nil {
			return err
		}
		b.trace.add("broadcast %s id=%s", envelope.Kind(), data.MessageID)
	}
	return nil
}

// The shared mock deliberately has no TouchSendLease hook. This local fake
// orders the initial heartbeat before the turn's state lookup.
type turnTraceState struct {
	*testutil.MockSessionStateRepository
	heartbeat chan struct{}
	once      sync.Once
}

func (s *turnTraceState) TouchSendLease(context.Context, string, string) error {
	s.once.Do(func() { close(s.heartbeat) })
	return nil
}

type turnTraceStep struct {
	kind string
	text string
	msg  output.LLMMessage
}

type turnTraceAgent struct {
	trace  turnTrace
	steps  []turnTraceStep
	result interfaces.SessionAgentTurnResult
	errors []string
	cancel context.CancelFunc
	// StreamAgentRun has a buffered channel. Only the cancellation scenario
	// uses it; these barriers let its client observe each stage before the
	// fake advances. Other scenarios exercise RunSessionTurn directly.
	started   <-chan struct{}
	committed <-chan struct{}
}

func (a *turnTraceAgent) RunTurn(ctx context.Context, req interfaces.SessionAgentTurnRequest) (interfaces.SessionAgentTurnResult, error) {
	if a.started != nil {
		<-a.started
	}
	var history []string
	for _, msg := range req.History {
		history = append(history, fmt.Sprintf("%s=%q", msg.Role, msg.Content))
	}
	a.trace.add("history %s", strings.Join(history, " "))
	for _, step := range a.steps {
		a.trace.add("call %s %q", step.kind, step.text)
		var err error
		switch step.kind {
		case "delta":
			req.Events.OnContentDelta(ctx, step.text)
		case "append":
			err = req.Events.OnConversationAppend(ctx, step.msg, interfaces.MessageAppendMeta{})
			if a.committed != nil && err == nil {
				<-a.committed
			}
		case "start":
			req.Events.OnToolCallStarted(ctx, step.text, "lookup", []byte(`{}`), "lookup")
		case "finish":
			req.Events.OnToolCallFinished(ctx, step.text, "ok", "finished")
		case "pull":
			var rows []output.LLMMessage
			rows, err = req.Events.PullInboundMessages(ctx)
			a.trace.add("pull rows=%d", len(rows))
		case "stop":
			var stop bool
			stop, err = req.Events.ShouldStop(ctx)
			a.trace.add("stop=%t", stop)
		case "cancel":
			a.cancel()
			a.trace.add("agent context error=%v", ctx.Err())
		default:
			panic("unknown scripted callback: " + step.kind)
		}
		// Void callbacks cannot fail; record the error returned by every
		// error-bearing callback, including nil, independently of the trace.
		if step.kind == "append" || step.kind == "pull" || step.kind == "stop" {
			a.errors = append(a.errors, fmt.Sprintf("%s: %v", step.kind, err))
		}
		if err != nil {
			// Like the real session service, propagate callback failures to the
			// runtime as RunTurn errors, while returning the scripted result.
			return a.result, err
		}
	}
	return a.result, nil
}

var _ interfaces.SessionAgentService = (*turnTraceAgent)(nil)
var _ interfaces.BroadcastService = turnTraceBroadcast{}

func turnTraceEvent(ev StreamEvent) string {
	names := [...]string{"TextDelta", "ToolCallStarted", "ToolCallFinished", "Done", "Error", "EnvironmentBooting", "EnvironmentReady", "EnvironmentFailed", "EnvironmentSleeping", "SessionSummaryUpdated", "Keepalive", "InboundInjected", "MessageCommitted", "TurnEnded", "StreamEnd"}
	line := fmt.Sprintf("stream %s id=%q pos=%d", names[ev.Kind], ev.MessageID, ev.Position)
	switch ev.Kind {
	case EventTextDelta:
		line += fmt.Sprintf(" delta=%q", ev.Delta)
	case EventToolCallStarted:
		line += fmt.Sprintf(" call=%s", ev.ToolCallStarted.CallID)
	case EventToolCallFinished:
		line += fmt.Sprintf(" call=%s", ev.ToolCallFinished.CallID)
	case EventDone:
		line += fmt.Sprintf(" stop=%s message=%q count=%d", ev.Done.StopReason, ev.Done.Message, ev.Done.TurnCount)
	case EventError:
		line += fmt.Sprintf(" error=%q", ev.Error.Message)
	case EventInboundInjected:
		line += fmt.Sprintf(" inbound=%s message=%s content=%q delivery=%s", ev.InboundInjected.InboundID, ev.InboundInjected.MessageID, ev.InboundInjected.Content, ev.InboundInjected.Delivery)
	case EventTurnEnded:
		line += fmt.Sprintf(" status=%s stop=%s", ev.TurnEnded.Status, ev.TurnEnded.StopReason)
	}
	return line
}

func TestSessionTurnTrace(t *testing.T) {
	assistant := func(text string, ids ...string) output.LLMMessage {
		msg := output.LLMMessage{Role: output.LLMRoleAssistant, Content: text}
		for _, id := range ids {
			msg.ToolCalls = append(msg.ToolCalls, output.LLMToolCall{ID: id, Name: "lookup", Arguments: []byte(`{}`)})
		}
		return msg
	}
	tool := func(id, text string) output.LLMMessage {
		return output.LLMMessage{Role: output.LLMMessageRole("tool:" + id), Content: text}
	}
	for _, tc := range []struct {
		name          string
		steps         []turnTraceStep
		result        interfaces.SessionAgentTurnResult
		failCreate    int
		failRead      bool
		inbound       bool
		cancelRequest bool
		wantErrors    string
		want          string
	}{
		{
			name: "text only",
			steps: []turnTraceStep{
				{kind: "stop"}, {kind: "pull"},
				{kind: "delta", text: "Hello"}, {kind: "delta", text: ", "}, {kind: "delta", text: "world"},
				{kind: "append", msg: assistant("")},
			},
			result:     interfaces.SessionAgentTurnResult{StopReason: "DONE", FinalMessage: "Hello, world"},
			wantErrors: "stop: <nil>\npull: <nil>\nappend: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call stop ""
stop=false
call pull ""
pull rows=0
call delta "Hello"
stream TextDelta id="id#1" pos=0 delta="Hello"
call delta ", "
stream TextDelta id="id#1" pos=0 delta=", "
call delta "world"
stream TextDelta id="id#1" pos=0 delta="world"
call append ""
create assistant/AGENT id=id#1 content="Hello, world" calls=[]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
increment ticket
stream Done id="" pos=0 stop=DONE message="Hello, world" count=1
view turn_ended status="completed" stop="DONE" text=false
stream MessageCommitted id="id#2" pos=3
stream TurnEnded id="" pos=0 status=completed stop=DONE
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "tool round",
			// Chips start after the assistant row is appended; they carry that
			// row's ID (contract §13.1), not the next response's.
			steps: []turnTraceStep{
				{kind: "append", msg: assistant("Looking", "a", "b")},
				{kind: "start", text: "a"}, {kind: "append", msg: tool("a", "result a")}, {kind: "finish", text: "a"},
				{kind: "start", text: "b"}, {kind: "append", msg: tool("b", "result b")}, {kind: "finish", text: "b"},
			},
			result:     interfaces.SessionAgentTurnResult{StopReason: "DONE", FinalMessage: "Found"},
			wantErrors: "append: <nil>\nappend: <nil>\nappend: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call append ""
call start "a"
stream ToolCallStarted id="id#1" pos=0 call=a
call append ""
call finish "a"
stream ToolCallFinished id="id#2" pos=0 call=a
call start "b"
stream ToolCallStarted id="id#1" pos=0 call=b
call append ""
create assistant/AGENT id=id#1 content="Looking" calls=[a b]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
create tool_result/SYSTEM id=id#2 content="ok" calls=[] call=a llm="result a"
broadcast MESSAGE_UPSERT id=id#2
stream MessageCommitted id="id#2" pos=3
create tool_result/SYSTEM id=id#3 content="ok" calls=[] call=b llm="result b"
broadcast MESSAGE_UPSERT id=id#3
stream MessageCommitted id="id#3" pos=4
call finish "b"
stream ToolCallFinished id="id#3" pos=0 call=b
increment ticket
stream Done id="" pos=0 stop=DONE message="Found" count=1
view turn_ended status="completed" stop="DONE" text=false
stream MessageCommitted id="id#4" pos=5
stream TurnEnded id="" pos=0 status=completed stop=DONE
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "repeated call id",
			steps: []turnTraceStep{
				{kind: "append", msg: assistant("First", "a")}, {kind: "start", text: "a"}, {kind: "append", msg: tool("a", "first result")},
				{kind: "append", msg: assistant("Second", "a")}, {kind: "start", text: "a"}, {kind: "append", msg: tool("a", "second result")},
				// Delay both finishes until both rows exist, so a map holding only
				// the latest ID cannot accidentally satisfy this FIFO assertion.
				{kind: "finish", text: "a"}, {kind: "finish", text: "a"},
			},
			result:     interfaces.SessionAgentTurnResult{StopReason: "DONE", FinalMessage: "Found twice"},
			wantErrors: "append: <nil>\nappend: <nil>\nappend: <nil>\nappend: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call append ""
call start "a"
stream ToolCallStarted id="id#1" pos=0 call=a
call append ""
create assistant/AGENT id=id#1 content="First" calls=[a]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
create tool_result/SYSTEM id=id#2 content="ok" calls=[] call=a llm="first result"
broadcast MESSAGE_UPSERT id=id#2
stream MessageCommitted id="id#2" pos=3
call append ""
call start "a"
stream ToolCallStarted id="id#3" pos=0 call=a
call append ""
create assistant/AGENT id=id#3 content="Second" calls=[a]
broadcast MESSAGE_UPSERT id=id#3
stream MessageCommitted id="id#3" pos=4
create tool_result/SYSTEM id=id#4 content="ok" calls=[] call=a llm="second result"
broadcast MESSAGE_UPSERT id=id#4
stream MessageCommitted id="id#4" pos=5
call finish "a"
stream ToolCallFinished id="id#2" pos=0 call=a
call finish "a"
stream ToolCallFinished id="id#4" pos=0 call=a
increment ticket
stream Done id="" pos=0 stop=DONE message="Found twice" count=1
view turn_ended status="completed" stop="DONE" text=false
stream MessageCommitted id="id#5" pos=6
stream TurnEnded id="" pos=0 status=completed stop=DONE
stream StreamEnd id="" pos=0
`,
		},
		{
			name:       "HITL",
			steps:      []turnTraceStep{{kind: "append", msg: assistant("Please approve", "a")}, {kind: "start", text: "a"}},
			result:     interfaces.SessionAgentTurnResult{StopReason: "AWAITING_USER", FinalMessage: "must not appear in Done"},
			wantErrors: "append: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call append ""
call start "a"
stream ToolCallStarted id="id#1" pos=0 call=a
create assistant/AGENT id=id#1 content="Please approve" calls=[a]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
increment ticket
stream Done id="" pos=0 stop=AWAITING_USER message="" count=1
view turn_ended status="completed" stop="AWAITING_USER" text=false
stream MessageCommitted id="id#2" pos=3
stream TurnEnded id="" pos=0 status=completed stop=AWAITING_USER
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "second append fails", failCreate: 2,
			// A tool round is persisted row by row: a failure leaves the
			// assistant without its tool result (the next load repairs the
			// history), and the turn ends as PERSISTENCE_ERROR, not a provider
			// failure.
			steps:      []turnTraceStep{{kind: "append", msg: assistant("Looking", "a")}, {kind: "append", msg: tool("a", "result a")}},
			result:     interfaces.SessionAgentTurnResult{StopReason: "DONE"},
			wantErrors: "append: <nil>\nappend: create failed",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call append ""
call append ""
create assistant/AGENT id=id#1 content="Looking" calls=[a]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
create tool_result/SYSTEM id=id#2 content="ok" calls=[] call=a llm="result a" ERROR create failed
stream Error id="" pos=0 error="create failed"
view notice status="" stop="" text=true
notice "The turn failed before it could finish. Please try again."
stream MessageCommitted id="id#3" pos=3
view turn_ended status="failed" stop="PERSISTENCE_ERROR" text=false
stream MessageCommitted id="id#4" pos=4
stream TurnEnded id="" pos=0 status=failed stop=PERSISTENCE_ERROR
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "read-back fails after persist", failRead: true,
			// Broadcast precedes read-back: a stored and broadcast row has no
			// MessageCommitted if read-back fails (clients dedupe by ID), and
			// the turn ends as PERSISTENCE_ERROR.
			steps:      []turnTraceStep{{kind: "append", msg: assistant("Stored")}},
			result:     interfaces.SessionAgentTurnResult{StopReason: "DONE"},
			wantErrors: "append: read-back failed",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call append ""
create assistant/AGENT id=id#1 content="Stored" calls=[]
broadcast MESSAGE_UPSERT id=id#1
stream Error id="" pos=0 error="read-back failed"
view notice status="" stop="" text=true
notice "The turn failed before it could finish. Please try again."
stream MessageCommitted id="id#2" pos=3
view turn_ended status="failed" stop="PERSISTENCE_ERROR" text=false
stream MessageCommitted id="id#3" pos=4
stream TurnEnded id="" pos=0 status=failed stop=PERSISTENCE_ERROR
stream StreamEnd id="" pos=0
`,
		},
		{
			name:   "provider error",
			result: interfaces.SessionAgentTurnResult{StopReason: "PROVIDER_ERROR", ProviderErr: errors.New("provider unavailable")},
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
view notice status="" stop="" text=true
notice "The turn failed before it could finish. Please try again."
stream MessageCommitted id="id#1" pos=2
increment ticket
stream Done id="" pos=0 stop=PROVIDER_ERROR message="" count=1
view turn_ended status="failed" stop="PROVIDER_ERROR" text=false
stream MessageCommitted id="id#2" pos=3
stream TurnEnded id="" pos=0 status=failed stop=PROVIDER_ERROR
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "cancellation mid-turn", cancelRequest: true,
			steps:      []turnTraceStep{{kind: "append", msg: assistant("Before cancellation")}, {kind: "cancel"}, {kind: "append", msg: assistant("After cancellation")}},
			result:     interfaces.SessionAgentTurnResult{StopReason: "CANCELLED"},
			wantErrors: "append: <nil>\nappend: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call append ""
create assistant/AGENT id=id#1 content="Before cancellation" calls=[]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
call cancel ""
agent context error=<nil>
call append ""
create assistant/AGENT id=id#2 content="After cancellation" calls=[]
broadcast MESSAGE_UPSERT id=id#2
stream MessageCommitted id="id#2" pos=3
increment ticket
stream Done id="" pos=0 stop=CANCELLED message="" count=1
view turn_ended status="completed" stop="CANCELLED" text=false
stream MessageCommitted id="id#3" pos=4
stream TurnEnded id="" pos=0 status=completed stop=CANCELLED
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "inbound before the turn", inbound: true,
			steps:      []turnTraceStep{{kind: "append", msg: assistant("Acknowledged")}},
			result:     interfaces.SessionAgentTurnResult{StopReason: "DONE", FinalMessage: "Acknowledged"},
			wantErrors: "append: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
claim next_iteration
promote [queued-message]
broadcast MESSAGE_UPSERT id=queued-message
stream InboundInjected id="" pos=0 inbound=inbound message=queued-message content="queued question" delivery=next_iteration
history system="system" user="question" user="queued question"
call append ""
create assistant/AGENT id=id#1 content="Acknowledged" calls=[]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
increment ticket
stream Done id="" pos=0 stop=DONE message="Acknowledged" count=1
view turn_ended status="completed" stop="DONE" text=false
stream MessageCommitted id="id#2" pos=3
stream TurnEnded id="" pos=0 status=completed stop=DONE
stream StreamEnd id="" pos=0
`,
		},
		{
			name: "stream reset between buffered rounds",
			// Starting a second assistant round seals the first with a
			// synthetic tool failure, so no stored round is left incomplete. Streamed text belongs only
			// to its own assistant even while both rows await persistence.
			steps: []turnTraceStep{
				{kind: "delta", text: "First"}, {kind: "append", msg: assistant("", "a")},
				{kind: "delta", text: "Second"}, {kind: "append", msg: assistant("", "b")},
			},
			result:     interfaces.SessionAgentTurnResult{StopReason: "AWAITING_USER", FinalMessage: "Second"},
			wantErrors: "append: <nil>\nappend: <nil>",
			want: `
stream Keepalive id="" pos=0
stream Keepalive id="" pos=0
history system="system" user="question"
call delta "First"
stream TextDelta id="id#1" pos=0 delta="First"
call append ""
call delta "Second"
stream TextDelta id="id#2" pos=0 delta="Second"
call append ""
create assistant/AGENT id=id#1 content="First" calls=[a]
broadcast MESSAGE_UPSERT id=id#1
stream MessageCommitted id="id#1" pos=2
create tool_result/SYSTEM id=id#3 content="ok" calls=[] call=a llm="{\"ok\":false,\"error\":\"tool round sealed incomplete (turn interrupted before tool finished)\"}"
broadcast MESSAGE_UPSERT id=id#3
stream MessageCommitted id="id#3" pos=3
create assistant/AGENT id=id#2 content="Second" calls=[b]
broadcast MESSAGE_UPSERT id=id#2
stream MessageCommitted id="id#2" pos=4
increment ticket
stream Done id="" pos=0 stop=AWAITING_USER message="" count=1
view turn_ended status="completed" stop="AWAITING_USER" text=false
stream MessageCommitted id="id#4" pos=5
stream TurnEnded id="" pos=0 status=completed stop=AWAITING_USER
stream StreamEnd id="" pos=0
`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace := turnTrace{entries: make(chan string)}
			heartbeat := make(chan struct{})
			started := make(chan struct{})
			committed := make(chan struct{}, 2)
			doneSeen := make(chan struct{})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			agent := &turnTraceAgent{trace: trace, steps: tc.steps, result: tc.result, cancel: cancel}
			if tc.cancelRequest {
				agent.started, agent.committed = started, committed
			}
			position := int64(1)
			positions := map[string]int64{"user-turn": 1}
			createCount := 0
			inboundID := "queued-message"
			tickets := &testutil.MockTicketRepository{
				CreateMessageFn: func(ctx context.Context, row ticket.Message) (string, time.Time, error) {
					createCount++
					var calls []string
					for _, call := range row.ToolCalls {
						calls = append(calls, call.ToolCallID)
					}
					line := fmt.Sprintf("create %s/%s id=%s content=%q calls=%v", row.Kind, row.Author, row.ID, row.Message, calls)
					if row.ToolCallID != nil {
						line += fmt.Sprintf(" call=%s llm=%q", *row.ToolCallID, *row.LLMContent)
					}
					if createCount == tc.failCreate {
						trace.add("%s ERROR create failed", line)
						return "", time.Time{}, errors.New("create failed")
					}
					if err := ctx.Err(); err != nil {
						return "", time.Time{}, err
					}
					trace.add("%s", line)
					position++
					positions[row.ID] = position
					return row.ID, time.Unix(1, 0), nil
				},
				PublishMessagesFn: func(ctx context.Context, ids []string, _ time.Time) error {
					trace.add("promote %v", ids)
					return ctx.Err()
				},
				GetMessageByIDFn: func(_ context.Context, id string) (*ticket.Message, error) {
					return &ticket.Message{ID: id, Kind: ticket.MessageKindProse, Author: ticket.AuthorUser, Message: "queued question"}, nil
				},
			}
			history := &testutil.MockConversationHistory{
				StateFn: func(context.Context, conversations.GetThread) (conversations.ThreadState, error) {
					<-heartbeat
					return conversations.ThreadState{OpenTurnID: "user-turn"}, nil
				},
				GetFn: func(_ context.Context, q conversations.GetMessage) (conversations.Message, error) {
					if tc.failRead && q.MessageID != "user-turn" {
						return conversations.Message{}, errors.New("read-back failed")
					}
					pos := positions[q.MessageID]
					return conversations.Message{ID: q.MessageID, Position: &pos}, nil
				},
				AppendFn: func(ctx context.Context, cmd conversations.Append) ([]conversations.Message, error) {
					if tc.cancelRequest {
						<-doneSeen
					}
					if err := ctx.Err(); err != nil {
						return nil, err
					}
					var rows []conversations.Message
					for _, msg := range cmd.Messages {
						var view conversations.EventView
						if err := msg.Payload.DecodeView(&view); err != nil {
							return nil, err
						}
						trace.add("view %s status=%q stop=%q text=%t", view.Kind, view.Status, view.StopReason, view.Text != "")
						if view.Text != "" {
							trace.add("notice %q", view.Text)
						}
						id, err := messageid.New()
						if err != nil {
							return nil, err
						}
						position++
						pos := position
						rows = append(rows, conversations.Message{ID: id, Position: &pos})
					}
					return rows, nil
				},
			}
			claimed := false
			state := &turnTraceState{heartbeat: heartbeat, MockSessionStateRepository: &testutil.MockSessionStateRepository{
				IncrementTurnCountFn: func(ctx context.Context, id string) error {
					trace.add("increment %s", id)
					return ctx.Err()
				},
				ClaimInboundPendingFn: func(_ context.Context, _ string, delivery ticket.SessionInboundDelivery) ([]ticket.SessionInbound, error) {
					if !tc.inbound || claimed {
						return nil, nil
					}
					claimed = true
					trace.add("claim %s", delivery)
					return []ticket.SessionInbound{{ID: "inbound", MessageID: &inboundID, Content: "queued question", Delivery: delivery}}, nil
				},
			}}
			r := Runtime{Tickets: tickets, Conversations: history, SessionState: state, SessionAgent: agent, Broadcast: turnTraceBroadcast{trace}}
			prepared := PreparedRun{OrgID: "org", ProjectID: "project", ChatThreadID: "thread", Ticket: &ticket.Ticket{ID: "ticket"}, Model: "test/model",
				History: []output.LLMMessage{{Role: output.LLMRoleSystem, Content: "system"}, {Role: output.LLMRoleUser, Content: "question"}}}
			events := make(chan StreamEvent)
			finished := make(chan struct{})
			go func() {
				defer close(finished)
				if tc.cancelRequest {
					r.StreamAgentRun(ctx, TurnInput{TicketID: "ticket"}, "lease", prepared)(func(ev StreamEvent) bool { events <- ev; return true })
					close(events)
				} else {
					r.RunSessionTurn(ctx, TurnInput{TicketID: "ticket"}, "lease", prepared, events)
				}
			}()
			var lines []string
			keepalives := 0
			timeout := time.NewTimer(5 * time.Second)
			defer timeout.Stop()
		collect:
			for {
				select {
				case line := <-trace.entries:
					lines = append(lines, line)
				case ev, ok := <-events:
					if !ok {
						break collect
					}
					lines = append(lines, turnTraceEvent(ev))
					if ev.Kind == EventKeepalive {
						keepalives++
						if keepalives == 2 {
							close(started)
						}
					}
					if tc.cancelRequest && ev.Kind == EventMessageCommitted {
						committed <- struct{}{}
					}
					if ev.Kind == EventDone {
						close(doneSeen)
					}
				case <-timeout.C:
					t.Fatalf("turn did not finish within five seconds; trace:\n%s", strings.Join(lines, "\n"))
				}
			}
			<-finished // synchronizes inspection of the fake's recorded errors
			ids := map[string]string{}
			uuid := regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}`)
			got := uuid.ReplaceAllStringFunc(strings.Join(lines, "\n"), func(id string) string {
				if ids[id] == "" {
					ids[id] = fmt.Sprintf("id#%d", len(ids)+1)
				}
				return ids[id]
			})
			want := strings.TrimSpace(tc.want)
			if got != want {
				gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
				for i := 0; i < max(len(gotLines), len(wantLines)); i++ {
					gotLine, wantLine := "<end>", "<end>"
					if i < len(gotLines) {
						gotLine = gotLines[i]
					}
					if i < len(wantLines) {
						wantLine = wantLines[i]
					}
					if gotLine != wantLine {
						t.Errorf("trace mismatch at line %d:\n got: %s\nwant: %s\n(trace lengths: got %d, want %d)", i+1, gotLine, wantLine, len(gotLines), len(wantLines))
						break
					}
				}
			}
			if gotErrors := strings.Join(agent.errors, "\n"); gotErrors != tc.wantErrors {
				t.Errorf("callback errors = %q, want %q", gotErrors, tc.wantErrors)
			}
			if tc.cancelRequest && ctx.Err() != context.Canceled {
				t.Error("request context was not cancelled inside RunTurn")
			}
		})
	}
	t.Run("message ID failure", func(t *testing.T) {
		t.Skip("messageid.New has no seam; production code must remain unchanged")
	})
}
