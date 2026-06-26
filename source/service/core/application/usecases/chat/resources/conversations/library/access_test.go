package library_test

import (
	"testing"
	"time"

	convlib "naokiagents/service/core/application/usecases/chat/resources/conversations/library"
	"naokiagents/service/core/domain/chat"
)

func TestRequireOwner_MatchesCreator(t *testing.T) {
	conv := chat.Conversation{CreatedBy: "acct-1"}
	if err := convlib.RequireOwner(conv, "acct-1"); err != nil {
		t.Fatalf("RequireOwner: %v", err)
	}
}

func TestRequireOwner_NotCreator_ReturnsNotFound(t *testing.T) {
	conv := chat.Conversation{CreatedBy: "acct-1"}
	if err := convlib.RequireOwner(conv, "acct-2"); err != chat.ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestRequireWritable_ActiveConversation(t *testing.T) {
	conv := chat.Conversation{}
	if err := convlib.RequireWritable(conv); err != nil {
		t.Fatalf("RequireWritable: %v", err)
	}
}

func TestRequireWritable_Archived_ReturnsNotFound(t *testing.T) {
	now := time.Now()
	conv := chat.Conversation{ArchivedAt: &now}
	if err := convlib.RequireWritable(conv); err != chat.ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}
