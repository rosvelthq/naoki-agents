package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

// TestEveryMethodValidatesTenant is a build rule, not a unit test: every
// method of the public API takes a command or query whose zero value — no
// OrganizationID — must be rejected by Validate. A method added without one
// fails here, so "the tenant is always explicit" cannot rot into prose.
func TestEveryMethodValidatesTenant(t *testing.T) {
	api := reflect.TypeFor[Conversations]()
	ctxType := reflect.TypeFor[context.Context]()
	validator := reflect.TypeFor[interface{ Validate() error }]()
	if api.NumMethod() == 0 {
		t.Fatal("Conversations has no methods")
	}
	for i := range api.NumMethod() {
		m := api.Method(i)
		if m.Type.NumIn() != 2 || m.Type.In(0) != ctxType {
			t.Errorf("%s: want (ctx, command), got %s", m.Name, m.Type)
			continue
		}
		arg := m.Type.In(1)
		if _, ok := arg.FieldByName("OrganizationID"); !ok {
			t.Errorf("%s: %s has no OrganizationID field", m.Name, arg.Name())
		}
		if !arg.Implements(validator) {
			t.Errorf("%s: %s has no Validate() error", m.Name, arg.Name())
			continue
		}
		zero := reflect.Zero(arg).Interface().(interface{ Validate() error })
		err := zero.Validate()
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "OrganizationID") {
			t.Errorf("%s: zero %s must fail on OrganizationID, got %v", m.Name, arg.Name(), err)
		}
	}
}

func ptr(s string) *string { return &s }

func mustPayload(t *testing.T, view, llm any) Payload {
	t.Helper()
	p, err := NewPayload(view, llm)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func agentRow(p Payload) NewMessage {
	return NewMessage{Type: TypeAssistant, AgentID: ptr("agent"), TurnID: ptr("turn"), Payload: p}
}

func TestNewMessageInvariants(t *testing.T) {
	forkAt, zero, negative := int64(41), int64(0), int64(-1)
	spawnedTicketID := "0190a000-0000-7000-8000-000000000001"
	// One LLM response = one row: text, reasoning and its calls together.
	response := agentRow(mustPayload(t,
		AssistantView{Text: "leo", Calls: []CallView{{ID: "c1", Name: "read_file", Preview: "read a.go"}, {ID: "c2", Name: "ls", Preview: "ls"}}},
		AssistantLLM{Reasoning: "pienso", ReasoningSignature: "rs", Calls: []CallLLM{
			{ID: "c1", Arguments: json.RawMessage(`{"path":"a.go"}`), ThoughtSignature: "sig"},
			{ID: "c2", Arguments: json.RawMessage(`{}`)},
		}}))

	result := NewMessage{Type: TypeToolResult, ToolCallID: ptr("c1"),
		Payload: mustPayload(t, ToolResultView{Preview: "ok"}, ToolResultLLM{Output: "package a"})}

	withCard := NewMessage{Type: TypeToolResult, ToolCallID: ptr("c2"),
		Payload: mustPayload(t, ToolResultView{Preview: "plan", Card: json.RawMessage(`{"kind":"plan","steps":["a"]}`)}, ToolResultLLM{Output: "{}"})}

	answer := NewMessage{Type: TypeToolResult, ToolCallID: ptr("ask-1"), AccountID: ptr("human"),
		Payload: mustPayload(t, ToolResultView{Preview: "yes", AnsweredBy: "human"}, ToolResultLLM{Output: "yes"})}

	valid := map[string]NewMessage{
		"user":             {Type: TypeUser, AccountID: ptr("human"), Payload: mustPayload(t, UserView{Text: "hi"}, nil)},
		"assistant text":   agentRow(mustPayload(t, AssistantView{Text: "done", Phase: "final"}, nil)),
		"response+calls":   response,
		"tool_result":      result,
		"result with card": withCard,
		"human answer":     answer,
		"platform agent":   {Type: TypeAssistant, TurnID: ptr("turn"), Payload: mustPayload(t, AssistantView{Text: "hola"}, nil)},
		// A response with no user row before it opens its own turn.
		"assistant without turn": {Type: TypeAssistant, Payload: mustPayload(t, AssistantView{Text: "resumen del job"}, nil)},
		"turn_ended":             {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventTurnEnded, Status: TurnInterrupted, StopReason: "user"}, nil)},
		"turn_ended with head": {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventTurnEnded, Status: TurnCompleted,
			HeadSHA: "902c910bfeb553777a4a98bb19ac7368c323de65", Branch: "naoki/exec/t1/1"}, nil)},
		"turn_ended head without branch": {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventTurnEnded, Status: TurnCompleted,
			HeadSHA: "902c910bfeb553777a4a98bb19ac7368c323de65"}, nil)},
		"nudge":           {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventNudge, Text: "keep going"}, nil)},
		"mode_changed":    {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventModeChanged, Mode: "plan"}, nil)},
		"forked":          {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventForked, ToThreadID: "child", AtPosition: &forkAt}, nil)},
		"forked at 0":     {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventForked, ToThreadID: "child", AtPosition: &zero}, nil)},
		"spawned ticket":  {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventSpawned, TicketID: spawnedTicketID, TicketKind: "ticket", Name: "Fix checkout"}, nil)},
		"spawned session": {Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventSpawned, TicketID: spawnedTicketID, TicketKind: "session", Name: "Implement checkout"}, nil)},
		"reasoning only":  agentRow(mustPayload(t, AssistantView{}, AssistantLLM{Reasoning: "solo pienso"})),
	}
	for name, m := range valid {
		if err := m.Validate(); err != nil {
			t.Errorf("%s: want valid, got %v", name, err)
		}
	}

	userWithAgent := valid["user"]
	userWithAgent.AgentID = ptr("agent")

	anonymousUser := valid["user"]
	anonymousUser.AccountID = nil

	assistantWithCallID := response
	assistantWithCallID.ToolCallID = ptr("c1")

	// The view is what leaves the service: unknown fields there are how raw
	// provider content would leak into the public API.
	leakyView := response
	leakyView.Payload = Payload{V: PayloadVersion,
		View: json.RawMessage(`{"text":"x","calls":[{"id":"c1","name":"read_file","preview":"x","arguments":{"path":"a.go"}}]}`),
		LLM:  json.RawMessage(`{"calls":[{"id":"c1","arguments":{}}]}`)}

	callsWithoutArguments := agentRow(mustPayload(t,
		AssistantView{Calls: []CallView{{ID: "c1", Name: "ls", Preview: "ls"}}}, nil))

	callsMismatch := agentRow(mustPayload(t,
		AssistantView{Calls: []CallView{{ID: "c1", Name: "ls", Preview: "ls"}}},
		AssistantLLM{Calls: []CallLLM{{ID: "c9", Arguments: json.RawMessage(`{}`)}}}))

	callsCountMismatch := agentRow(mustPayload(t,
		AssistantView{Calls: []CallView{{ID: "c1", Name: "ls", Preview: "ls"}}},
		AssistantLLM{Calls: []CallLLM{{ID: "c1", Arguments: json.RawMessage(`{}`)}, {ID: "c2", Arguments: json.RawMessage(`{}`)}}}))

	// Within one response an id must be unique, or a result could not tell
	// which call it answers (across responses ids repeat: providers reuse them).
	repeatedID := agentRow(mustPayload(t,
		AssistantView{Calls: []CallView{{ID: "c1", Name: "ls", Preview: "a"}, {ID: "c1", Name: "ls", Preview: "b"}}},
		AssistantLLM{Calls: []CallLLM{{ID: "c1", Arguments: json.RawMessage(`{}`)}, {ID: "c1", Arguments: json.RawMessage(`{}`)}}}))

	answerWithoutAuthor := answer
	answerWithoutAuthor.AccountID = nil

	authorWithoutAnswer := result
	authorWithoutAnswer.AccountID = ptr("human")

	resultWithoutCall := result
	resultWithoutCall.ToolCallID = nil

	turnEndedNoStatus := NewMessage{Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventTurnEnded}, nil)}
	unknownEvent := NewMessage{Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: "interrupted"}, nil)}
	modeWithoutMode := NewMessage{Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventModeChanged}, nil)}

	turnEnded := func(sha, branch string) NewMessage {
		return NewMessage{Type: TypeEvent, Payload: mustPayload(t,
			EventView{Kind: EventTurnEnded, Status: TurnCompleted, HeadSHA: sha, Branch: branch}, nil)}
	}
	headOnNudge := NewMessage{Type: TypeEvent, Payload: mustPayload(t,
		EventView{Kind: EventNudge, Text: "x", HeadSHA: "902c910bfeb553777a4a98bb19ac7368c323de65"}, nil)}

	forked := func(to string, at *int64) NewMessage {
		return NewMessage{Type: TypeEvent, Payload: mustPayload(t, EventView{Kind: EventForked, ToThreadID: to, AtPosition: at}, nil)}
	}
	forkOnNudge := NewMessage{Type: TypeEvent, Payload: mustPayload(t,
		EventView{Kind: EventNudge, Text: "x", ToThreadID: "child", AtPosition: &forkAt}, nil)}
	spawned := func(ticketID, kind, name string) NewMessage {
		return NewMessage{Type: TypeEvent, Payload: mustPayload(t,
			EventView{Kind: EventSpawned, TicketID: ticketID, TicketKind: kind, Name: name}, nil)}
	}
	spawnOnNotice := NewMessage{Type: TypeEvent, Payload: mustPayload(t,
		EventView{Kind: EventNotice, Text: "x", TicketID: spawnedTicketID, TicketKind: "ticket", Name: "Fix"}, nil)}

	wrongVersion := valid["user"]
	wrongVersion.Payload.V = 2

	invalidRows := map[string]NewMessage{
		"user with agent":             userWithAgent,
		"user without account":        anonymousUser,
		"assistant with tool_call_id": assistantWithCallID,
		"raw arguments in view":       leakyView,
		"calls without arguments":     callsWithoutArguments,
		"calls mismatch":              callsMismatch,
		"calls count mismatch":        callsCountMismatch,
		"repeated id in response":     repeatedID,
		"answer without account":      answerWithoutAuthor,
		"account without answeredBy":  authorWithoutAnswer,
		"result without call id":      resultWithoutCall,
		"turn_ended without status":   turnEndedNoStatus,
		"legacy interrupted kind":     unknownEvent,
		"mode_changed without mode":   modeWithoutMode,
		"short head sha":              turnEnded("902c910", "main"),
		"uppercase head sha":          turnEnded("902C910BFEB553777A4A98BB19AC7368C323DE65", "main"),
		"non-hex head sha":            turnEnded("zzzc910bfeb553777a4a98bb19ac7368c323de65", "main"),
		"branch without head":         turnEnded("", "main"),
		"branch with spaces":          turnEnded("902c910bfeb553777a4a98bb19ac7368c323de65", "a b"),
		"head on a nudge":             headOnNudge,
		"forked without child":        forked("", &forkAt),
		"forked without position":     forked("child", nil),
		"forked at negative position": forked("child", &negative),
		"fork link on a nudge":        forkOnNudge,
		"spawned without ticket":      spawned("", "ticket", "Fix"),
		"spawned with invalid ticket": spawned("not-a-uuid", "ticket", "Fix"),
		"spawned without kind":        spawned(spawnedTicketID, "", "Fix"),
		"spawned with invalid kind":   spawned(spawnedTicketID, "project", "Fix"),
		"spawned without name":        spawned(spawnedTicketID, "ticket", " "),
		"spawn fields on a notice":    spawnOnNotice,
		"payload version from future": wrongVersion,
		"retired type tool_call":      {Type: "tool_call", Payload: valid["user"].Payload},
		"retired type reasoning":      {Type: "reasoning", Payload: valid["user"].Payload},
	}
	for name, m := range invalidRows {
		if err := m.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: want ErrInvalid, got %v", name, err)
		}
	}
}

func TestRedactOnlyTypesWithProviderContent(t *testing.T) {
	// Redacting an assistant row drops its reasoning and call arguments; the
	// text and the call names stay in the view.
	ok := Redact{OrganizationID: "org", Types: []Type{TypeAssistant, TypeToolResult}, Before: time.Now()}
	if err := ok.Validate(); err != nil {
		t.Fatalf("want valid, got %v", err)
	}
	for _, typ := range []Type{TypeUser, TypeEvent} {
		bad := ok
		bad.Types = []Type{typ}
		if err := bad.Validate(); !errors.Is(err, ErrInvalid) {
			t.Errorf("redacting %s: want ErrInvalid, got %v", typ, err)
		}
	}
}

func TestDecodeLLMAfterRedaction(t *testing.T) {
	p := mustPayload(t, ToolResultView{Preview: "ok"}, ToolResultLLM{Output: "secret"})
	p.LLM = nil
	var out ToolResultLLM
	if err := p.DecodeLLM(&out); !errors.Is(err, ErrRedacted) {
		t.Fatalf("want ErrRedacted, got %v", err)
	}
	var v ToolResultView
	if err := p.DecodeView(&v); err != nil || v.Preview != "ok" {
		t.Fatalf("view must survive redaction: %+v %v", v, err)
	}
}
