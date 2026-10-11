//go:build integration

package threadturn_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"testing"

	_ "github.com/lib/pq"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/threadturn"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/sessions/turngate"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime"
	"naokiagents/services/agentruntime/hatsu"
	"naokiagents/services/conversations"
	conversationspg "naokiagents/services/conversations/postgres"
)

// Two replicas share nothing but the database: each has its own in-memory
// turngate. The interrupt reaches replica B, the turn runs on replica A, and
// only the durable event can stop it.

type history struct{ conversations.Conversations }

func (history) BuildLLMHistory(context.Context, []conversations.Message, interfaces.HistoryOptions) ([]output.LLMMessage, error) {
	return nil, nil
}
func (history) RepairLLMHistory(messages []output.LLMMessage) []output.LLMMessage { return messages }

type readTool struct{}

func (readTool) Schema() output.ToolSchema               { return output.ToolSchema{Name: "read_file"} }
func (readTool) ToHumanString(output.LLMToolCall) string { return "read_file" }
func (readTool) Execute(context.Context, output.LLMToolCall) (agentloop.ToolOutput, error) {
	return agentloop.ToolOutput{Content: "ok"}, nil
}

// agent keeps calling a tool; onCall runs while the call is in flight.
type agent struct {
	calls  int
	onCall func(call int)
	answer bool // reply and finish instead of calling a tool
}

func (a *agent) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	a.calls++
	if a.onCall != nil {
		a.onCall(a.calls)
	}
	if a.answer {
		return output.LLMSendResponse{Content: "done", FinishReason: output.FinishStop}, nil
	}
	return output.LLMSendResponse{
		ToolCalls:    []output.LLMToolCall{{ID: "c", Name: "read_file", Arguments: json.RawMessage(`{}`)}},
		FinishReason: output.FinishToolUse,
	}, nil
}
func (*agent) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (*agent) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

type fixture struct {
	svc     conversations.Conversations
	hist    history
	org     string
	account string
	thread  string
}

func setup(t *testing.T) fixture {
	t.Helper()
	dsn := os.Getenv("CONVERSATIONS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CONVERSATIONS_TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	var account, org string
	if err := db.QueryRowContext(ctx, `INSERT INTO idn_accounts (id,rid,name) VALUES (uuidv7(),uuidv7(),'threadturn replicas') RETURNING id`).Scan(&account); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `INSERT INTO org_organizations (id,name,namespace,creator_account_id) VALUES (uuidv7(),'threadturn replicas','turn-'||uuidv7()::text,$1) RETURNING id`, account).Scan(&org); err != nil {
		t.Fatal(err)
	}
	svc := conversationspg.New(db)
	th, err := svc.CreateThread(ctx, conversations.CreateThread{OrganizationID: org, Type: conversations.ThreadAssistant, CreatedBy: &account, Members: []string{account}})
	if err != nil {
		t.Fatal(err)
	}
	return fixture{svc: svc, hist: history{svc}, org: org, account: account, thread: th.ID}
}

func (f fixture) openTurn(t *testing.T) threadturn.Marker {
	t.Helper()
	payload, err := conversations.NewPayload(conversations.UserView{Text: "go"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Append(context.Background(), conversations.Append{
		OrganizationID: f.org, ThreadID: f.thread,
		Messages: []conversations.NewMessage{{Type: conversations.TypeUser, AccountID: &f.account, Payload: payload}},
	}); err != nil {
		t.Fatal(err)
	}
	marker, err := threadturn.Current(context.Background(), f.hist, f.org, f.thread)
	if err != nil {
		t.Fatal(err)
	}
	return marker
}

// runOnReplica runs one turn the way the use cases do: the replica's gate, the
// engine with ShouldStop wired to the thread, and turn_ended at the end.
func (f fixture) runOnReplica(t *testing.T, gate interfaces.TurngateService, marker threadturn.Marker, llm *agent) agentloop.RunResult {
	t.Helper()
	ctx, end := gate.Begin(context.Background(), f.thread)
	defer end()
	traits := agentloop.NaokiToolTraits()
	res, err := hatsu.New(hatsu.Config{MaxIterations: 10, ReadOnlyTools: traits.ReadOnlyTools, ProductiveTools: traits.ProductiveTools, ProductivePathArgs: traits.ProductivePathArgs, PinnedTool: traits.PinnedTool}, nil).Run(ctx, agentruntime.Input{
		Conversation: agentloop.Conversation{{Role: output.LLMRoleSystem, Content: "test"}},
		Tools:        []agentloop.Tool{readTool{}},
		LLMClient:    llm,
		Events: &agentloop.RunEvents{ShouldStop: func(c context.Context) (bool, error) {
			return threadturn.ShouldStop(c, f.hist, f.org, f.thread, marker.Position)
		}},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	status := threadturn.Status(string(res.StopReason), false)
	if _, err := threadturn.End(context.WithoutCancel(ctx), f.hist, f.org, f.thread, marker, status, string(res.StopReason)); err != nil {
		t.Fatalf("End: %v", err)
	}
	return agentloop.RunResult{Result: res}
}

func (f fixture) lastTurnEnded(t *testing.T) conversations.EventView {
	t.Helper()
	rows, err := f.svc.Tail(context.Background(), conversations.Tail{OrganizationID: f.org, ThreadID: f.thread, MaxRows: 1})
	if err != nil || len(rows) != 1 || rows[0].Type != conversations.TypeEvent {
		t.Fatalf("tail = %+v, %v; want one event row", rows, err)
	}
	var view conversations.EventView
	if err := rows[0].Payload.DecodeView(&view); err != nil {
		t.Fatal(err)
	}
	if view.Kind != conversations.EventTurnEnded {
		t.Fatalf("last row kind = %q, want turn_ended", view.Kind)
	}
	return view
}

func TestInterruptOnAnotherReplicaStopsTheTurn(t *testing.T) {
	f := setup(t)
	replicaA, replicaB := turngate.NewService(), turngate.NewService()
	marker := f.openTurn(t)

	heldByB := true
	llm := &agent{onCall: func(call int) {
		if call != 1 {
			return
		}
		// The user's interrupt lands on replica B mid-iteration.
		requested, err := threadturn.RequestInterrupt(context.Background(), f.svc, f.org, f.thread)
		if err != nil || !requested {
			t.Errorf("RequestInterrupt = %v, %v; want a durable request", requested, err)
		}
		heldByB = replicaB.Interrupt(f.thread)
		state, err := f.svc.ThreadState(context.Background(), conversations.GetThread{OrganizationID: f.org, ThreadID: f.thread})
		if err != nil || state.RunningTurnID != marker.ID {
			t.Errorf("mid-turn state = %+v, %v; want turn %s running", state, err, marker.ID)
		}
	}}
	res := f.runOnReplica(t, replicaA, marker, llm)

	if heldByB {
		t.Fatal("replica B claims the turn: the test no longer separates the replicas")
	}
	if res.StopReason != agentloop.StopInterrupted {
		t.Fatalf("StopReason = %q, want INTERRUPTED", res.StopReason)
	}
	if llm.calls != 1 {
		t.Fatalf("LLM calls = %d, want 1 (stopped at the next iteration)", llm.calls)
	}
	if view := f.lastTurnEnded(t); view.Status != conversations.TurnInterrupted {
		t.Fatalf("turn_ended status = %q, want interrupted", view.Status)
	}
	state, err := f.svc.ThreadState(context.Background(), conversations.GetThread{OrganizationID: f.org, ThreadID: f.thread})
	if err != nil || state.RunningTurnID != "" || state.OpenTurnID != marker.ID {
		t.Fatalf("state = %+v, %v; want the turn still current but no longer running", state, err)
	}
}

func TestInterruptOfAnEarlierTurnDoesNotStopTheNext(t *testing.T) {
	f := setup(t)
	gate := turngate.NewService()
	first := f.openTurn(t)
	if _, err := threadturn.RequestInterrupt(context.Background(), f.svc, f.org, f.thread); err != nil {
		t.Fatal(err)
	}
	if res := f.runOnReplica(t, gate, first, &agent{}); res.StopReason != agentloop.StopInterrupted {
		t.Fatalf("first turn StopReason = %q, want INTERRUPTED", res.StopReason)
	}

	second := f.openTurn(t)
	res := f.runOnReplica(t, gate, second, &agent{answer: true})
	if res.StopReason != agentloop.StopDone {
		t.Fatalf("second turn StopReason = %q, want DONE (the old interrupt is not for it)", res.StopReason)
	}
	if view := f.lastTurnEnded(t); view.Status != conversations.TurnCompleted {
		t.Fatalf("turn_ended status = %q, want completed", view.Status)
	}
}

func TestInterruptWithNoTurnRunningWritesNothing(t *testing.T) {
	f := setup(t)
	requested, err := threadturn.RequestInterrupt(context.Background(), f.svc, f.org, f.thread)
	if err != nil || requested {
		t.Fatalf("empty thread: RequestInterrupt = %v, %v; want nothing to interrupt", requested, err)
	}
	marker := f.openTurn(t)
	if res := f.runOnReplica(t, turngate.NewService(), marker, &agent{answer: true}); res.StopReason != agentloop.StopDone {
		t.Fatalf("StopReason = %q, want DONE", res.StopReason)
	}
	requested, err = threadturn.RequestInterrupt(context.Background(), f.svc, f.org, f.thread)
	if err != nil || requested {
		t.Fatalf("ended turn: RequestInterrupt = %v, %v; want nothing to interrupt", requested, err)
	}
	if view := f.lastTurnEnded(t); view.Status != conversations.TurnCompleted {
		t.Fatalf("an interrupt after the turn ended must write nothing; last row status %q", view.Status)
	}
}
