package conversationsbridge

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/domain/chat"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/services/conversations"
)

func TestTicketRoundTripLegacyForms(t *testing.T) {
	t.Parallel()

	accountID := "account-1"
	agentID := "agent-1"
	parentID := "parent-1"
	callID := "call-1"
	llmOutput := `{"card":"plan_backlog","items":[1]}`
	now := time.Date(2026, time.October, 3, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		threadType conversations.ThreadType
		message    ticket.Message
		wantType   conversations.Type
		wantSig    ticket.Significance
	}{
		{
			name: "S1 published session user", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "s1", AccountID: &accountID, Author: ticket.AuthorUser, Kind: ticket.MessageKindProse, Message: "hello", CreatedAt: now},
			wantType: conversations.TypeUser, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "S2 queued session user", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "s2", AccountID: &accountID, Author: ticket.AuthorUser, Kind: ticket.MessageKindProse, Message: "later", DeferPublish: true, CreatedAt: now},
			wantType: conversations.TypeUser, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "S6 assistant response with calls", threadType: conversations.ThreadAssistant,
			message: ticket.Message{ID: "s6-assistant", AgentID: &agentID, Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant, Message: "working", CreatedAt: now, ToolCalls: []ticket.MessageToolCall{
				{ToolCallID: "call-a", Name: "first", Arguments: `{"n":1}`, HumanPreview: "first preview", Position: 0, ThoughtSignature: "sig-a"},
				{ToolCallID: "call-b", Name: "second", Arguments: "not-json", HumanPreview: "second preview", Position: 1, ThoughtSignature: "sig-b"},
			}},
			wantType: conversations.TypeAssistant, wantSig: ticket.SignificanceLoop,
		},
		{
			name: "S6 nudge without account", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "s6-nudge", Author: ticket.AuthorUser, Kind: ticket.MessageKindProse, Message: "continue", CreatedAt: now},
			wantType: conversations.TypeEvent, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "S7 sealed tool round", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "s7", Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult, Message: "ok", LLMContent: stringPointer(`{"ok":false,"error":"tool round sealed incomplete"}`), ToolCallID: &callID, CreatedAt: now},
			wantType: conversations.TypeToolResult, wantSig: ticket.SignificanceLoop,
		},
		{
			name: "S9 human ask answer", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "s9", Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult, Message: "yes", LLMContent: stringPointer("yes"), ToolCallID: &callID, CreatedAt: now},
			wantType: conversations.TypeToolResult, wantSig: ticket.SignificanceLoop,
		},
		{
			name: "A2 reply assistant", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "a2", ParentMessageID: &parentID, AgentID: &agentID, Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant, Message: "reply", CreatedAt: now},
			wantType: conversations.TypeAssistant, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "A4 failed turn notice", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "a4", ParentMessageID: &parentID, Author: ticket.AuthorSystem, Kind: ticket.MessageKindProse, Message: "Agent turn failed: boom", CreatedAt: now},
			wantType: conversations.TypeEvent, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "T1 discussion reply", threadType: conversations.ThreadDiscussion,
			message:  ticket.Message{ID: "t1", ParentMessageID: &parentID, AccountID: &accountID, Author: ticket.AuthorUser, Kind: ticket.MessageKindProse, Message: "reply", CreatedAt: now},
			wantType: conversations.TypeUser, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "J2 system reply", threadType: conversations.ThreadSystem,
			message:  ticket.Message{ID: "j2", ParentMessageID: &parentID, Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant, Message: "job reply", CreatedAt: now},
			wantType: conversations.TypeAssistant, wantSig: ticket.SignificanceLoop,
		},
		{
			name: "system root notice", threadType: conversations.ThreadSystem,
			message:  ticket.Message{ID: "system", Author: ticket.AuthorSystem, Kind: ticket.MessageKindProse, Message: "notice", CreatedAt: now},
			wantType: conversations.TypeEvent, wantSig: ticket.SignificanceTurn,
		},
		{
			name: "tool result card", threadType: conversations.ThreadAssistant,
			message:  ticket.Message{ID: "card", Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult, Message: "card preview", LLMContent: &llmOutput, ToolCallID: &callID, CreatedAt: now},
			wantType: conversations.TypeToolResult, wantSig: ticket.SignificanceLoop,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			turnID := "turn-1"
			written, err := TicketToNew(tt.message, &turnID)
			if err != nil {
				t.Fatalf("TicketToNew: %v", err)
			}
			if written.Type != tt.wantType {
				t.Fatalf("type = %q, want %q", written.Type, tt.wantType)
			}
			row := materialize(written, tt.message.DeferPublish, now)
			got, err := TicketRows([]conversations.Message{row}, tt.threadType)
			if err != nil {
				t.Fatalf("TicketRows: %v", err)
			}
			if len(got) != 1 {
				t.Fatalf("projected %d messages, want 1", len(got))
			}
			assertTicketEquivalent(t, got[0], tt.message, tt.wantSig)
		})
	}
}

func TestTicketRoundTripPreservesToolCallOrderAndName(t *testing.T) {
	t.Parallel()

	callID := "call-b"
	output := "result"
	assistant := ticket.Message{ID: "assistant", Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant, ToolCalls: []ticket.MessageToolCall{
		{ToolCallID: "call-a", Name: "alpha", Arguments: `{"a":1}`, HumanPreview: "A", Position: 0},
		{ToolCallID: callID, Name: "beta", Arguments: `{"b":2}`, HumanPreview: "B", Position: 1},
	}}
	result := ticket.Message{ID: "result", Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult, Message: "ok", LLMContent: &output, ToolCallID: &callID}
	turnID := "turn"
	first, err := TicketToNew(assistant, &turnID)
	if err != nil {
		t.Fatal(err)
	}
	second, err := TicketToNew(result, &turnID)
	if err != nil {
		t.Fatal(err)
	}
	rows := []conversations.Message{materialize(first, false, time.Time{}), materialize(second, false, time.Time{})}
	got, err := TicketRows(rows, conversations.ThreadAssistant)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].ToolCalls[0].Name != "alpha" || got[0].ToolCalls[1].Name != "beta" {
		t.Fatalf("call order = [%s, %s], want [alpha, beta]", got[0].ToolCalls[0].Name, got[0].ToolCalls[1].Name)
	}
	if got[1].ToolName == nil || *got[1].ToolName != "beta" {
		t.Fatalf("tool result name = %v, want beta", got[1].ToolName)
	}
}

func TestChatRoundTripLegacyForms(t *testing.T) {
	t.Parallel()

	accountID := "account-1"
	now := time.Date(2026, time.October, 3, 12, 0, 0, 0, time.UTC)
	errorText := "failed"
	tests := []struct {
		name     string
		message  chat.Message
		wantType conversations.Type
	}{
		{name: "C1 user", message: chat.Message{ID: "user", AccountID: &accountID, Role: chat.RoleUser, Content: mustJSON(t, chat.UserContent{Text: "hello"}), CreatedAt: now}, wantType: conversations.TypeUser},
		{name: "C2 assistant", message: chat.Message{ID: "assistant", Role: chat.RoleAssistant, Content: mustJSON(t, chat.AssistantContent{Text: "answer", ReasoningContent: "think", ToolCalls: []chat.ToolCallContent{
			{CallID: "one", ToolName: "first", Arguments: json.RawMessage(`{"x":1}`), ThoughtSignature: "sig-1"},
			{CallID: "two", ToolName: "second", Arguments: json.RawMessage(`{"x":2}`), ThoughtSignature: "sig-2"},
		}}), CreatedAt: now}, wantType: conversations.TypeAssistant},
		{name: "C2 tool result", message: chat.Message{ID: "result", Role: chat.RoleToolResult, Content: mustJSON(t, chat.ToolResultContent{CallID: "one", Output: `{"card":"plan_backlog"}`, Error: &errorText}), CreatedAt: now}, wantType: conversations.TypeToolResult},
		{name: "C2 nudge", message: chat.Message{ID: "nudge", Role: chat.RoleUser, Content: mustJSON(t, chat.UserContent{Text: "continue"}), CreatedAt: now}, wantType: conversations.TypeEvent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			turnID := "turn"
			written, err := ChatToNew(tt.message, &turnID)
			if err != nil {
				t.Fatal(err)
			}
			if written.Type != tt.wantType {
				t.Fatalf("type = %q, want %q", written.Type, tt.wantType)
			}
			got, err := ChatRows([]conversations.Message{materialize(written, false, now)})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 {
				t.Fatalf("projected %d messages, want 1", len(got))
			}
			if got[0].Role != tt.message.Role || !jsonEqual(got[0].Content, tt.message.Content) {
				t.Fatalf("round trip = role %q content %s, want role %q content %s", got[0].Role, got[0].Content, tt.message.Role, tt.message.Content)
			}
		})
	}
}

func TestToolResultCardMatchesMigrationRule(t *testing.T) {
	t.Parallel()

	tests := []struct {
		output   string
		wantCard bool
	}{
		{output: `{"card":"plan_backlog","items":[]}`, wantCard: true},
		{output: ` { "card" : "plan_backlog" } `, wantCard: true},
		{output: `{"card":12}`, wantCard: false},
		{output: `["card"]`, wantCard: false},
		{output: `not json`, wantCard: false},
	}
	for _, tt := range tests {
		got := conversations.ResultCard(tt.output)
		if (len(got) > 0) != tt.wantCard {
			t.Errorf("resultCard(%q) present = %v, want %v", tt.output, len(got) > 0, tt.wantCard)
		}
		if tt.wantCard && !jsonEqual(got, []byte(tt.output)) {
			t.Errorf("resultCard(%q) = %s", tt.output, got)
		}
	}
}

func TestChatRowsMarksInterruptedAssistant(t *testing.T) {
	t.Parallel()

	assistantPayload, _ := conversations.NewPayload(conversations.AssistantView{Text: "partial"}, nil)
	eventPayload, _ := conversations.NewPayload(conversations.EventView{Kind: conversations.EventTurnEnded, Status: conversations.TurnInterrupted}, nil)
	position1, position2 := int64(1), int64(2)
	rows := []conversations.Message{
		{ID: "assistant", Type: conversations.TypeAssistant, Position: &position1, Payload: assistantPayload},
		{ID: "ended", Type: conversations.TypeEvent, Position: &position2, Payload: eventPayload},
	}
	got, err := ChatRows(rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || !got[0].Interrupted {
		t.Fatalf("projected messages = %#v, want one interrupted assistant", got)
	}
}

// materialize stores a row the way the service does: a published row gets a
// position and its publication time together (thr_messages_published CHECK).
func materialize(message conversations.NewMessage, queued bool, createdAt time.Time) conversations.Message {
	var position *int64
	var publishedAt *time.Time
	if !queued {
		value := int64(1)
		position = &value
		at := createdAt
		publishedAt = &at
	}
	return conversations.Message{
		OrganizationID: "organization-1", ID: message.ID, ThreadID: "thread-1", Position: position, PublishedAt: publishedAt,
		Type: message.Type, AccountID: message.AccountID, AgentID: message.AgentID,
		ParentMessageID: message.ParentMessageID, TurnID: message.TurnID,
		ToolCallID: message.ToolCallID, Payload: message.Payload, CreatedAt: createdAt,
	}
}

func assertTicketEquivalent(t *testing.T, got, want ticket.Message, wantSignificance ticket.Significance) {
	t.Helper()
	if got.ID != want.ID || got.Author != want.Author || got.Kind != want.Kind || got.Message != want.Message ||
		!reflect.DeepEqual(got.AccountID, want.AccountID) || !reflect.DeepEqual(got.AgentID, want.AgentID) ||
		!reflect.DeepEqual(got.ParentMessageID, want.ParentMessageID) || !reflect.DeepEqual(got.ToolCallID, want.ToolCallID) ||
		!reflect.DeepEqual(got.LLMContent, want.LLMContent) || !reflect.DeepEqual(got.ToolCalls, want.ToolCalls) {
		t.Fatalf("round trip mismatch\n got: %#v\nwant: %#v", got, want)
	}
	if got.Significance != wantSignificance {
		t.Fatalf("significance = %q, want %q", got.Significance, wantSignificance)
	}
	if (got.PublishedAt == nil) != want.DeferPublish {
		t.Fatalf("PublishedAt nil = %v, want %v", got.PublishedAt == nil, want.DeferPublish)
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func jsonEqual(a, b []byte) bool {
	var left, right any
	return json.Unmarshal(a, &left) == nil && json.Unmarshal(b, &right) == nil && reflect.DeepEqual(left, right)
}

func stringPointer(value string) *string { return &value }

// An ask's question and options are what the user sees: both write paths put
// them in the view, where /v2's pendingAsk reads them (e2e E2).
func TestAskCallsCarryTheirInteraction(t *testing.T) {
	t.Parallel()

	askArgs := `{"question":"¿Color?","kind":"choice","options":["rojo","azul"]}`
	want := &conversations.Interaction{Kind: "choice", Question: "¿Color?", Options: []string{"rojo", "azul"}, AllowCustom: true}
	turnID := "turn"
	viewOf := func(t *testing.T, row conversations.NewMessage) conversations.AssistantView {
		t.Helper()
		var view conversations.AssistantView
		if err := json.Unmarshal(row.Payload.View, &view); err != nil {
			t.Fatal(err)
		}
		return view
	}

	ticketRow, err := TicketToNew(ticket.Message{ID: "a", Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant, ToolCalls: []ticket.MessageToolCall{
		{ToolCallID: "c1", Name: conversations.AskToolName, Arguments: askArgs},
		{ToolCallID: "c2", Name: "read_file", Arguments: `{"question":"not an ask"}`},
	}}, &turnID)
	if err != nil {
		t.Fatal(err)
	}
	chatRow, err := ChatToNew(chat.Message{ID: "b", Role: chat.RoleAssistant, Content: mustJSON(t, chat.AssistantContent{ToolCalls: []chat.ToolCallContent{
		{CallID: "c1", ToolName: conversations.AskToolName, Arguments: json.RawMessage(askArgs)},
	}})}, &turnID)
	if err != nil {
		t.Fatal(err)
	}
	for name, view := range map[string]conversations.AssistantView{"ticket": viewOf(t, ticketRow), "chat": viewOf(t, chatRow)} {
		if !reflect.DeepEqual(view.Calls[0].Interaction, want) {
			t.Errorf("%s: interaction = %+v, want %+v", name, view.Calls[0].Interaction, want)
		}
	}
	if got := viewOf(t, ticketRow).Calls[1].Interaction; got != nil {
		t.Errorf("a non-ask call must have no interaction, got %+v", got)
	}
}

func TestToolViewsCarryArgsAndRealResult(t *testing.T) {
	t.Parallel()
	callID := "call-1"
	long := strings.Repeat("x", 5000)

	// Ticket (session) assistant call: args redacted in the view, exact in llm.
	row, err := TicketToNew(ticket.Message{ID: "a1", Author: ticket.AuthorAgent, Kind: ticket.MessageKindAssistant,
		ToolCalls: []ticket.MessageToolCall{{ToolCallID: callID, Name: "http_request", Arguments: `{"url":"u","api_key":"sk-1","max_tokens":5}`, HumanPreview: "GET u"}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var av conversations.AssistantView
	if err := row.Payload.DecodeView(&av); err != nil {
		t.Fatal(err)
	}
	if got := string(av.Calls[0].Args); strings.Contains(got, "sk-1") || !strings.Contains(got, `"max_tokens":5`) || !strings.Contains(got, `"api_key":"[redacted]"`) {
		t.Fatalf("args = %s", got)
	}
	var llm conversations.AssistantLLM
	if err := row.Payload.DecodeLLM(&llm); err != nil || !strings.Contains(string(llm.Calls[0].Arguments), "sk-1") {
		t.Fatalf("llm arguments must stay exact: %v %s", err, llm.Calls[0].Arguments)
	}

	// Ticket tool result: real output (capped), human summary only as fallback.
	out := long
	row, err = TicketToNew(ticket.Message{ID: "t1", Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult, Message: "ok", LLMContent: &out, ToolCallID: &callID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var tv conversations.ToolResultView
	if err := row.Payload.DecodeView(&tv); err != nil {
		t.Fatal(err)
	}
	if len([]rune(tv.Preview)) != 4000 || tv.Summary != "ok" {
		t.Fatalf("preview runes = %d summary = %q", len([]rune(tv.Preview)), tv.Summary)
	}
	empty := ""
	row, err = TicketToNew(ticket.Message{ID: "t2", Author: ticket.AuthorSystem, Kind: ticket.MessageKindToolResult, Message: "ok", LLMContent: &empty, ToolCallID: &callID}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := row.Payload.DecodeView(&tv); err != nil || tv.Preview != "ok" {
		t.Fatalf("fallback preview = %q %v", tv.Preview, err)
	}

	// Chat rows: args and the raised result cap.
	content, _ := json.Marshal(chat.AssistantContent{ToolCalls: []chat.ToolCallContent{{CallID: callID, ToolName: "x", Arguments: json.RawMessage(`{"password":"p","q":"a"}`)}}})
	row, err = ChatToNew(chat.Message{ID: "c1", Role: chat.RoleAssistant, Content: content}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := row.Payload.DecodeView(&av); err != nil || string(av.Calls[0].Args) != `{"password":"[redacted]","q":"a"}` {
		t.Fatalf("chat args = %s %v", av.Calls[0].Args, err)
	}
	content, _ = json.Marshal(chat.ToolResultContent{CallID: callID, Output: long})
	row, err = ChatToNew(chat.Message{ID: "c2", Role: chat.RoleToolResult, Content: content}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := row.Payload.DecodeView(&tv); err != nil || len([]rune(tv.Preview)) != 4000 {
		t.Fatalf("chat preview runes = %d %v", len([]rune(tv.Preview)), err)
	}
}
