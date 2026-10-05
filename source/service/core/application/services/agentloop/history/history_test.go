package history

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/services/messageattachments"
	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

func TestBuildDecodesResponseAndRepairsMissingToolResults(t *testing.T) {
	callA := "call-a"
	callB := "call-b"
	rows := []conversations.Message{
		message(t, conversations.TypeUser, "user", nil, conversations.UserView{Text: "hello"}, nil),
		message(t, conversations.TypeAssistant, "assistant", nil,
			conversations.AssistantView{Text: "I will check.", Calls: []conversations.CallView{{ID: callA, Name: "read", Preview: "read a"}, {ID: callB, Name: "list", Preview: "list"}}},
			conversations.AssistantLLM{Reasoning: "think", Calls: []conversations.CallLLM{{ID: callA, Arguments: json.RawMessage(`{"path":"a"}`), ThoughtSignature: "sig-a"}, {ID: callB, Arguments: json.RawMessage(`{}`)}}}),
		message(t, conversations.TypeToolResult, "result-b", &callB, conversations.ToolResultView{}, conversations.ToolResultLLM{Output: "b result"}),
		message(t, conversations.TypeEvent, "notice", nil, conversations.EventView{Kind: conversations.EventNotice, Text: "system note"}, nil),
	}

	got, err := Build(context.Background(), rows, Options{IncludeReasoning: true})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got) != 5 {
		t.Fatalf("got %d messages, want 5: %#v", len(got), got)
	}
	if got[1].Role != output.LLMRoleAssistant || got[1].Content != "I will check." || got[1].ReasoningContent != "think" {
		t.Fatalf("assistant = %#v", got[1])
	}
	if len(got[1].ToolCalls) != 2 || got[1].ToolCalls[0].ID != callA || got[1].ToolCalls[0].Name != "read" || string(got[1].ToolCalls[0].Arguments) != `{"path":"a"}` || got[1].ToolCalls[0].ThoughtSignature != "sig-a" || got[1].ToolCalls[1].ID != callB || got[1].ToolCalls[1].Name != "list" || string(got[1].ToolCalls[1].Arguments) != `{}` {
		t.Fatalf("tool calls = %#v", got[1].ToolCalls)
	}
	if got[2].Role != output.LLMMessageRole("tool:"+callA) || got[2].Content != MissingToolResult {
		t.Fatalf("missing result = %#v", got[2])
	}
	if got[3].Role != output.LLMMessageRole("tool:"+callB) || got[3].Content != "b result" {
		t.Fatalf("stored result = %#v", got[3])
	}
	if got[4].Role != output.LLMRoleSystem || got[4].Content != "system note" {
		t.Fatalf("notice = %#v", got[4])
	}
}

func TestBuildReasoningIsOptIn(t *testing.T) {
	rows := []conversations.Message{
		message(t, conversations.TypeAssistant, "assistant", nil, conversations.AssistantView{Text: "answer"}, conversations.AssistantLLM{Reasoning: "private thought"}),
	}
	got, err := Build(context.Background(), rows, Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if got[0].ReasoningContent != "" {
		t.Fatalf("reasoning was forwarded without opt-in: %#v", got[0])
	}
}

func TestBuildUsesTheAcceptedEventRoles(t *testing.T) {
	rows := []conversations.Message{
		message(t, conversations.TypeEvent, "nudge", nil, conversations.EventView{Kind: conversations.EventNudge, Text: "please continue"}, nil),
		message(t, conversations.TypeEvent, "notice", nil, conversations.EventView{Kind: conversations.EventNotice, Text: "system notice"}, nil),
		message(t, conversations.TypeEvent, "compacted", nil, conversations.EventView{Kind: conversations.EventCompacted}, nil),
	}
	got, err := Build(context.Background(), rows, Options{})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got) != 2 || got[0].Role != output.LLMRoleUser || got[0].Content != "please continue" || got[1].Role != output.LLMRoleSystem || got[1].Content != "system notice" {
		t.Fatalf("event replay = %#v", got)
	}
}

func TestBuildRejectsRedactedAssistantWithCalls(t *testing.T) {
	now := time.Now()
	row := message(t, conversations.TypeAssistant, "assistant", nil,
		conversations.AssistantView{Text: "I will check", Calls: []conversations.CallView{{ID: "call", Name: "read", Preview: "read"}}},
		conversations.AssistantLLM{Calls: []conversations.CallLLM{{ID: "call", Arguments: json.RawMessage(`{}`)}}})
	row.RedactedAt = &now
	_, err := Build(context.Background(), []conversations.Message{row}, Options{})
	if !errors.Is(err, conversations.ErrRedacted) {
		t.Fatalf("Build error = %v, want ErrRedacted", err)
	}
}

func TestBuildReplaysRedactedAssistantWithoutCalls(t *testing.T) {
	now := time.Now()
	row := message(t, conversations.TypeAssistant, "assistant", nil, conversations.AssistantView{Text: "durable text"}, nil)
	row.RedactedAt = &now
	got, err := Build(context.Background(), []conversations.Message{row}, Options{IncludeReasoning: true})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(got) != 1 || got[0].Role != output.LLMRoleAssistant || got[0].Content != "durable text" || got[0].ReasoningContent != "" {
		t.Fatalf("redacted text response = %#v", got)
	}
}

func TestBuildAppliesAttachmentsToUserRows(t *testing.T) {
	rows := []conversations.Message{message(t, conversations.TypeUser, "user", nil, conversations.UserView{Text: "image"}, nil)}
	attachments := &attachmentStub{byMessage: map[string][]thread.MessageAttachment{"user": {{MessageID: "user"}}}}
	got, err := Build(context.Background(), rows, Options{Attachments: attachments, Model: "model"})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !attachments.listed || !attachments.applied || got[0].Content != "image with attachment" {
		t.Fatalf("attachments not applied: listed=%v applied=%v messages=%#v", attachments.listed, attachments.applied, got)
	}
}

func message(t *testing.T, typ conversations.Type, id string, toolCallID *string, view, llm any) conversations.Message {
	t.Helper()
	payload, err := conversations.NewPayload(view, llm)
	if err != nil {
		t.Fatalf("NewPayload: %v", err)
	}
	return conversations.Message{ID: id, Type: typ, ToolCallID: toolCallID, Payload: payload}
}

type attachmentStub struct {
	messageattachments.NoopService
	byMessage map[string][]thread.MessageAttachment
	listed    bool
	applied   bool
}

func (s *attachmentStub) ListForMessages(context.Context, []string) (map[string][]thread.MessageAttachment, error) {
	s.listed = true
	return s.byMessage, nil
}

func (s *attachmentStub) ApplyToUserMessage(_ context.Context, msg *output.LLMMessage, attachments []thread.MessageAttachment, _ string) error {
	s.applied = len(attachments) > 0
	msg.Content += " with attachment"
	return nil
}

func withTurn(m conversations.Message, turn string) conversations.Message {
	m.TurnID = &turn
	return m
}

// Tail keeps the newest rows, so a long thread's window can open mid-turn.
// The history must still open on a user turn (session hotfix #337), without
// ever dropping anything from a thread that fits.
func TestBuildTrimsATurnCutByTheWindow(t *testing.T) {
	call := "c1"
	reply := func(id string) conversations.Message {
		return message(t, conversations.TypeAssistant, id, nil, conversations.AssistantView{Text: id}, nil)
	}
	user := func(id string) conversations.Message {
		return message(t, conversations.TypeUser, id, nil, conversations.UserView{Text: id}, nil)
	}
	result := message(t, conversations.TypeToolResult, "r0", &call, conversations.ToolResultView{}, conversations.ToolResultLLM{Output: "out"})

	cases := []struct {
		name      string
		rows      []conversations.Message
		wantFirst string
		wantLen   int
	}{
		{
			// u0 fell off the window: its reply and result are dropped.
			name:      "window opens mid-turn",
			rows:      []conversations.Message{withTurn(reply("a0"), "u0"), withTurn(result, "u0"), user("u1"), withTurn(reply("a1"), "u1")},
			wantFirst: "u1", wantLen: 2,
		},
		{
			name:      "whole thread is untouched",
			rows:      []conversations.Message{user("u0"), withTurn(reply("a0"), "u0")},
			wantFirst: "u0", wantLen: 2,
		},
		{
			// A job's opening summary is its own turn; its replies hang under it.
			name:      "a response that opened its own turn is kept",
			rows:      []conversations.Message{withTurn(reply("s0"), "s0"), withTurn(reply("s1"), "s0")},
			wantFirst: "s0", wantLen: 2,
		},
		{
			name:      "rows outside any turn are kept",
			rows:      []conversations.Message{message(t, conversations.TypeEvent, "n0", nil, conversations.EventView{Kind: conversations.EventNotice, Text: "n0"}, nil), user("u0")},
			wantFirst: "n0", wantLen: 2,
		},
		{
			// One turn longer than the window: keep it, minus orphan results,
			// rather than replay an empty history.
			name:      "a turn longer than the window is kept",
			rows:      []conversations.Message{withTurn(result, "u0"), withTurn(reply("a0"), "u0"), withTurn(reply("a1"), "u0")},
			wantFirst: "a0", wantLen: 2,
		},
	}
	for _, c := range cases {
		got, err := Build(context.Background(), c.rows, Options{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if len(got) == 0 {
			t.Errorf("%s: empty history, want %d starting with %q", c.name, c.wantLen, c.wantFirst)
			continue
		}
		if len(got) != c.wantLen || got[0].Content != c.wantFirst {
			t.Errorf("%s: got %d messages starting with %q, want %d starting with %q", c.name, len(got), got[0].Content, c.wantLen, c.wantFirst)
		}
	}
}

// A stopped turn tells the model it was stopped on purpose, where it happened,
// so it does not resume the request that was cut (Claude Code's
// "[Request interrupted by user]"; Codex's turn_aborted). Completed and failed
// turns leave nothing.
func TestBuildNotesAnInterruptedTurnWhereItHappened(t *testing.T) {
	user := func(id string) conversations.Message {
		return message(t, conversations.TypeUser, id, nil, conversations.UserView{Text: id}, nil)
	}
	ended := func(turn string, status conversations.TurnStatus) conversations.Message {
		return withTurn(message(t, conversations.TypeEvent, "e-"+turn, nil,
			conversations.EventView{Kind: conversations.EventTurnEnded, Status: status, StopReason: string(status)}, nil), turn)
	}
	rows := []conversations.Message{
		user("u0"), ended("u0", conversations.TurnInterrupted),
		user("u1"), ended("u1", conversations.TurnCompleted),
		user("u2"), ended("u2", conversations.TurnFailed),
		user("u3"),
	}
	got, err := Build(context.Background(), rows, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var shape []string
	for _, m := range got {
		shape = append(shape, string(m.Role)+":"+m.Content)
	}
	want := []string{"user:u0", "user:" + InterruptedTurnNote, "user:u1", "user:u2", "user:u3"}
	if strings.Join(shape, "|") != strings.Join(want, "|") {
		t.Fatalf("history = %v, want %v", shape, want)
	}
}

// Rows migrated from the old chat carry turn_ended{interrupted} before the
// turn's response. The note still goes after the turn's last row: never
// between a call and its result, which would make the repair invent a missing
// result and drop the real one.
func TestBuildNotesTheInterruptedTurnAtItsEndWhereverTheEventSits(t *testing.T) {
	call := "c1"
	user := func(id string) conversations.Message {
		return message(t, conversations.TypeUser, id, nil, conversations.UserView{Text: id}, nil)
	}
	event := withTurn(message(t, conversations.TypeEvent, "e0", nil,
		conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnInterrupted, StopReason: "INTERRUPTED"}, nil), "u0")
	reply := withTurn(message(t, conversations.TypeAssistant, "a0", nil,
		conversations.AssistantView{Text: "I will inspect it.", Calls: []conversations.CallView{{ID: call, Name: "read"}}},
		conversations.AssistantLLM{Calls: []conversations.CallLLM{{ID: call, Arguments: []byte(`{}`)}}}), "u0")
	result := withTurn(message(t, conversations.TypeToolResult, "r0", &call, conversations.ToolResultView{Preview: "ok"}, conversations.ToolResultLLM{Output: "real result"}), "u0")

	got, err := Build(context.Background(), []conversations.Message{user("u0"), event, reply, result, user("u1")}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var shape []string
	for _, m := range got {
		shape = append(shape, string(m.Role)+":"+m.Content)
	}
	want := []string{"user:u0", "assistant:I will inspect it.", "tool:c1:real result", "user:" + InterruptedTurnNote, "user:u1"}
	if strings.Join(shape, "|") != strings.Join(want, "|") {
		t.Fatalf("history = %v\nwant      %v", shape, want)
	}
}
