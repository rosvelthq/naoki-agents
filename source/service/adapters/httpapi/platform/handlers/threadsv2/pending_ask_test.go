package threadsv2

import (
	"testing"

	"naokiagents/services/conversations"
)

// The assistant chat answers an ask with a message, never a tool result; in a
// session a newer user row does not answer it (sending is refused meanwhile).
func TestGetThread_AssistantAskIsAnsweredByANewerUserRow(t *testing.T) {
	userRow := func(t *testing.T, e *env) {
		e.conv.add(conversations.Message{Type: conversations.TypeUser, AccountID: strp(accountID),
			Payload: payload(t, conversations.UserView{Text: "a"}, nil)})
	}
	assistant := newEnv(conversations.ThreadAssistant).allowAll()
	ask(t, assistant, "c1", true)
	if _, out := assistant.thread(t); out.PendingAsk == nil {
		t.Fatal("assistant: unanswered ask must be pending")
	}
	userRow(t, assistant)
	if _, out := assistant.thread(t); out.PendingAsk != nil {
		t.Fatalf("assistant: pendingAsk = %+v after the user answered by message", out.PendingAsk)
	}

	session := newEnv(conversations.ThreadChat).allowAll()
	m := ask(t, session, "c1", true)
	userRow(t, session)
	if _, out := session.thread(t); out.PendingAsk == nil || out.PendingAsk.MessageID != m.ID {
		t.Fatalf("session: pendingAsk = %+v, want the ask still open", out.PendingAsk)
	}
}
