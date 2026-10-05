package pendingask_test

import (
	"testing"

	"naokiagents/service/core/application/library/pendingask"
	"naokiagents/services/conversations"
)

func TestFindAssistantUserAnswerClosesAsk(t *testing.T) {
	rows := []conversations.Message{
		assistant(t, "ask", "call-1"),
		user(t, "answer", "yes"),
	}
	if got, ok := pendingask.Find(rows, conversations.ThreadAssistant); ok {
		t.Fatalf("Find() = %+v, true; want no pending ask after newer user row", got)
	}
	if got, ok := pendingask.Find(rows, conversations.ThreadChat); !ok || got.MessageID != "ask" {
		t.Fatalf("Find() for CHAT = %+v, %v; want ask still open", got, ok)
	}
}

func TestFindMatchesRepeatedCallIDToNearestAssistant(t *testing.T) {
	callID := "reused"
	rows := []conversations.Message{
		assistant(t, "older", callID),
		result(t, "older-result", callID),
		assistant(t, "newer", callID),
	}
	got, ok := pendingask.Find(rows, conversations.ThreadChat)
	if !ok || got.MessageID != "newer" || got.ToolCallID != callID {
		t.Fatalf("Find() = %+v, %v; want newer/%s", got, ok, callID)
	}
}

func TestFindAnsweredNewestAskDoesNotRevealOlderAsk(t *testing.T) {
	rows := []conversations.Message{
		assistant(t, "older", "call-old"),
		assistant(t, "newer", "call-new"),
		result(t, "answer", "call-new"),
	}
	if got, ok := pendingask.Find(rows, conversations.ThreadDiscussion); ok {
		t.Fatalf("Find() = %+v, true; want answered newest ask to supersede older ask", got)
	}
}

func assistant(t *testing.T, id, callID string) conversations.Message {
	t.Helper()
	interaction := &conversations.Interaction{Kind: "confirm", Question: "Continue?", AllowCustom: true}
	payload, err := conversations.NewPayload(conversations.AssistantView{Calls: []conversations.CallView{{
		ID: callID, Name: conversations.AskToolName, Preview: "Continue?", Interaction: interaction,
	}}}, conversations.AssistantLLM{Calls: []conversations.CallLLM{{ID: callID, Arguments: []byte(`{"question":"Continue?"}`)}}})
	if err != nil {
		t.Fatal(err)
	}
	return conversations.Message{ID: id, Type: conversations.TypeAssistant, Payload: payload}
}

func user(t *testing.T, id, text string) conversations.Message {
	t.Helper()
	payload, err := conversations.NewPayload(conversations.UserView{Text: text}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return conversations.Message{ID: id, Type: conversations.TypeUser, Payload: payload}
}

func result(t *testing.T, id, callID string) conversations.Message {
	t.Helper()
	payload, err := conversations.NewPayload(conversations.ToolResultView{Preview: "ok"}, conversations.ToolResultLLM{Output: "ok"})
	if err != nil {
		t.Fatal(err)
	}
	return conversations.Message{ID: id, Type: conversations.TypeToolResult, ToolCallID: &callID, Payload: payload}
}
