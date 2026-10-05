package postgresql_test

// contextanalysis reads the chat JSON of the messages the bridge projects (R15).
// It lives in an adapter module because the core may not import adapters
// (depguard core-inward-only), and this module already depends on both.

import (
	"encoding/json"
	"testing"

	"naokiagents/service/adapters/repositories/conversationsbridge"
	"naokiagents/service/core/application/services/chat/contextanalysis"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func TestAnalyzeMessagesStillReadsAssistantJSONProjectedByBridge(t *testing.T) {
	assistantPayload, err := conversations.NewPayload(
		conversations.AssistantView{Calls: []conversations.CallView{{ID: "ask-1", Name: "naoki_ask_user"}}},
		conversations.AssistantLLM{Calls: []conversations.CallLLM{{
			ID: "ask-1", Arguments: json.RawMessage(`{"topic":"product_surface","question":"Where will it run?"}`),
		}}},
	)
	if err != nil {
		t.Fatal(err)
	}
	userPayload, err := conversations.NewPayload(conversations.UserView{Text: "A browser web app"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, second := int64(1), int64(2)
	rows, err := conversationsbridge.ChatRows([]conversations.Message{
		{ID: "assistant", Type: conversations.TypeAssistant, Position: &first, Payload: assistantPayload},
		{ID: "user", Type: conversations.TypeUser, Position: &second, Payload: userPayload},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := contextanalysis.AnalyzeMessages(rows)
	topic, ok := got.AnsweredTopics[chat.TopicProductSurface]
	if !ok || topic.Question != "Where will it run?" || topic.Answer != "A browser web app" || topic.Source != "ask_user" {
		t.Fatalf("product surface = %#v, present = %v", topic, ok)
	}
	if got.ProductType != "web" {
		t.Fatalf("ProductType = %q, want web", got.ProductType)
	}
}
