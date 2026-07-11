package library_test

import (
	"encoding/json"
	"testing"
	"time"

	sendlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send/library"
	"naokiagents/service/core/ports/output"
)

func TestToolRoundJournal_FlushesAtomically(t *testing.T) {
	t.Parallel()
	j := &sendlib.ToolRoundJournal{}
	asst := output.LLMMessage{
		Role: output.LLMRoleAssistant,
		ToolCalls: []output.LLMToolCall{
			{ID: "a", Name: "write_file", Arguments: json.RawMessage(`{}`)},
			{ID: "b", Name: "edit_file", Arguments: json.RawMessage(`{}`)},
		},
	}
	if got := j.Push(asst); len(got) != 0 {
		t.Fatalf("hold assistant, got %d", len(got))
	}
	if got := j.Push(output.LLMMessage{Role: output.LLMMessageRole("tool:a"), Content: "wa"}); len(got) != 0 {
		t.Fatalf("hold after first tool, got %d", len(got))
	}
	got := j.Push(output.LLMMessage{Role: output.LLMMessageRole("tool:b"), Content: "wb"})
	if len(got) != 3 {
		t.Fatalf("flush len=%d want 3", len(got))
	}
	if got[0].Role != output.LLMRoleAssistant || got[1].Role != output.LLMMessageRole("tool:a") || got[2].Role != output.LLMMessageRole("tool:b") {
		t.Fatalf("order %+v", got)
	}
}

func TestToolRoundJournal_SealIncomplete(t *testing.T) {
	t.Parallel()
	j := &sendlib.ToolRoundJournal{}
	_ = j.Push(output.LLMMessage{
		Role: output.LLMRoleAssistant,
		ToolCalls: []output.LLMToolCall{
			{ID: "a", Name: "write_file", Arguments: json.RawMessage(`{}`)},
			{ID: "b", Name: "shell_run", Arguments: json.RawMessage(`{}`)},
		},
	})
	_ = j.Push(output.LLMMessage{Role: output.LLMMessageRole("tool:a"), Content: "ok"})
	got := j.Seal()
	if len(got) != 3 {
		t.Fatalf("seal len=%d want 3", len(got))
	}
	if got[2].Role != output.LLMMessageRole("tool:b") {
		t.Fatalf("missing synthetic b: %+v", got[2])
	}
}

func TestMissingToolResults(t *testing.T) {
	t.Parallel()
	in := []output.LLMMessage{
		{
			Role: output.LLMRoleAssistant,
			ToolCalls: []output.LLMToolCall{
				{ID: "a", Name: "x", Arguments: json.RawMessage(`{}`)},
				{ID: "b", Name: "y", Arguments: json.RawMessage(`{}`)},
			},
		},
		{Role: output.LLMMessageRole("tool:a"), Content: "1"},
	}
	missing := sendlib.MissingToolResults(in)
	if len(missing) != 1 || missing[0].Role != output.LLMMessageRole("tool:b") {
		t.Fatalf("missing=%+v", missing)
	}
}

func TestPlanToolHistoryHeals_TimestampsBetween(t *testing.T) {
	t.Parallel()
	asstAt := time.Date(2026, 7, 10, 18, 30, 31, 0, time.UTC)
	userAt := time.Date(2026, 7, 10, 18, 36, 23, 0, time.UTC)
	rows := []sendlib.TimedLLMMessage{
		{
			CreatedAt: asstAt,
			Message: output.LLMMessage{
				Role: output.LLMRoleAssistant,
				ToolCalls: []output.LLMToolCall{
					{ID: "a", Name: "write_file", Arguments: json.RawMessage(`{}`)},
					{ID: "b", Name: "edit_file", Arguments: json.RawMessage(`{}`)},
				},
			},
		},
		{CreatedAt: userAt, Message: output.LLMMessage{Role: output.LLMRoleUser, Content: "sigues ahí?"}},
	}
	heals := sendlib.PlanToolHistoryHeals(rows)
	if len(heals) != 2 {
		t.Fatalf("heals=%d want 2", len(heals))
	}
	for i, h := range heals {
		if !h.CreatedAt.After(asstAt) || !h.CreatedAt.Before(userAt) {
			t.Fatalf("heal[%d] at %v not between %v and %v", i, h.CreatedAt, asstAt, userAt)
		}
	}
	if !heals[0].CreatedAt.Before(heals[1].CreatedAt) {
		t.Fatalf("heal timestamps not ordered: %v %v", heals[0].CreatedAt, heals[1].CreatedAt)
	}
}
