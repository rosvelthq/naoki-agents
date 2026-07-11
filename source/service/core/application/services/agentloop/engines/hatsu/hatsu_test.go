package hatsu

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

func TestEmitSiteCount(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read hatsu dir: %v", err)
	}

	var productiveAppends, seedAppends, emits int
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(".", f.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", f.Name(), err)
		}
		src := string(b)
		productiveAppends += strings.Count(src, "append(s.messages,")
		seedAppends += strings.Count(src, "append(agentloop.Conversation(nil),")
		emits += strings.Count(src, "emitAppend(ctx,")
	}

	const expectedAppendSites = 7
	const expectedSeedSites = 1
	const expectedEmitSites = 7
	if productiveAppends != expectedAppendSites || seedAppends != expectedSeedSites || emits != expectedEmitSites {
		t.Fatalf("productive appends=%d seed appends=%d emit sites=%d, want %d/%d/%d; add emitAppend for new productive appends or update this test intentionally",
			productiveAppends, seedAppends, emits, expectedAppendSites, expectedSeedSites, expectedEmitSites)
	}
}

func TestOnConversationAppend_FiresAtEverySite_Loop(t *testing.T) {
	reader := &fakeTool{name: "read_file"}
	agent := &fakeAgent{responses: []output.LLMSendResponse{
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c2", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c3", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			Content:      "done",
			FinishReason: output.FinishStop,
		},
	}}

	var got []output.LLMMessageRole
	in := newRunInput(agent, reader)
	in.Events = &agentloop.RunEvents{
		OnConversationAppend: func(_ context.Context, msg output.LLMMessage) error {
			got = append(got, msg.Role)
			return nil
		},
	}

	res, err := New(Config{MaxIterations: 8}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone {
		t.Fatalf("StopReason = %q", res.StopReason)
	}

	want := []output.LLMMessageRole{
		output.LLMRoleAssistant, toolResultRole("c1"),
		output.LLMRoleAssistant, toolResultRole("c2"),
		output.LLMRoleAssistant, toolResultRole("c3"),
		output.LLMRoleUser,
		output.LLMRoleAssistant,
	}
	if len(got) != len(want) {
		t.Fatalf("append roles=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("append[%d]=%q, want %q (all %v)", i, got[i], want[i], got)
		}
	}
}

func TestOnConversationAppend_FiresAtEverySite_Nudges(t *testing.T) {
	var got []string
	events := &agentloop.RunEvents{
		OnConversationAppend: func(_ context.Context, msg output.LLMMessage) error {
			got = append(got, msg.Content)
			return nil
		},
	}
	s := &loopState{
		cfg:         Config{MaxWallClock: time.Hour},
		tokenBudget: 100,
		totalTokens: 80,
		startedAt:   time.Now().Add(-50 * time.Minute),
		events:      events,
	}
	if err := s.tokenNudgeIfNeeded(context.Background()); err != nil {
		t.Fatalf("tokenNudgeIfNeeded: %v", err)
	}
	if err := s.deadlineNudgeIfNeeded(context.Background()); err != nil {
		t.Fatalf("deadlineNudgeIfNeeded soft: %v", err)
	}

	s2 := &loopState{
		cfg:       Config{MaxWallClock: time.Hour},
		startedAt: time.Now().Add(-55 * time.Minute),
		events:    events,
	}
	if err := s2.deadlineNudgeIfNeeded(context.Background()); err != nil {
		t.Fatalf("deadlineNudgeIfNeeded final: %v", err)
	}

	if len(got) != 3 {
		t.Fatalf("append count=%d, want 3 (%v)", len(got), got)
	}
	for _, want := range []string{"token budget", "time budget", "TIME IS ALMOST UP"} {
		var found bool
		for _, msg := range got {
			if strings.Contains(msg, want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing nudge containing %q in %v", want, got)
		}
	}
}

func TestOnConversationAppend_ErrorAborts(t *testing.T) {
	persistErr := errors.New("persist failed")
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "done",
		FinishReason: output.FinishStop,
	}}}
	state := &loopState{
		messages:    []output.LLMMessage{{Role: output.LLMRoleSystem, Content: "seed"}},
		llm:         agent,
		cfg:         Config{MaxIterations: 3}.withDefaults(),
		failures:    make(map[failureKey]int),
		stall:       newStallDetector(0, 0),
		startedAt:   time.Now(),
		events:      &agentloop.RunEvents{OnConversationAppend: func(context.Context, output.LLMMessage) error { return persistErr }},
		tokenBudget: 0,
	}

	res, err := state.runLoop(context.Background())
	if !errors.Is(err, persistErr) {
		t.Fatalf("err=%v, want persist err", err)
	}
	if res.StopReason != agentloop.StopPersistenceError {
		t.Fatalf("StopReason=%q, want PERSISTENCE_ERROR", res.StopReason)
	}
	if len(state.messages) != 1 {
		t.Fatalf("messages len=%d, want seed only after revert", len(state.messages))
	}
}

func TestOnConversationAppend_NilCallback_Compat(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "done",
		FinishReason: output.FinishStop,
	}}}
	res, err := New(Config{}, nil).Run(context.Background(), newRunInput(agent))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone {
		t.Fatalf("StopReason = %q, want DONE", res.StopReason)
	}
}

func TestOnConversationAppend_PersistsBeforeSSEVisibleEvents(t *testing.T) {
	var order []string
	tool := &fakeTool{name: "read_file"}
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		ToolCalls:    []output.LLMToolCall{{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
		FinishReason: output.FinishToolUse,
	}}}
	in := newRunInput(agent, tool)
	in.Events = &agentloop.RunEvents{
		OnConversationAppend: func(_ context.Context, msg output.LLMMessage) error {
			order = append(order, "append:"+string(msg.Role))
			return nil
		},
		OnTurn: func(context.Context, agentloop.TurnEvent) {
			order = append(order, "visible:turn")
		},
		OnToolCall: func(context.Context, agentloop.ToolCallEvent) {
			order = append(order, "visible:tool_call")
		},
		OnToolResult: func(context.Context, agentloop.ToolResultEvent) {
			order = append(order, "visible:tool_result")
		},
	}

	_, err := New(Config{MaxIterations: 1}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	wantPrefix := []string{
		"visible:tool_call",
		"append:assistant",
		"visible:turn",
		"append:" + string(toolResultRole("c1")),
		"visible:tool_result",
	}
	if len(order) < len(wantPrefix) {
		t.Fatalf("order too short: %v", order)
	}
	for i := range wantPrefix {
		if order[i] != wantPrefix[i] {
			t.Fatalf("order[%d]=%q, want %q (all %v)", i, order[i], wantPrefix[i], order)
		}
	}
}
