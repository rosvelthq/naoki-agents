package helpers

import (
	"encoding/json"
	"testing"
)

// MESSAGE_UPSERT carries the human author as account_id (E8). It is additive:
// message_author keeps its old value, and rows without a person omit it.
func TestMessageUpsertData_AccountID(t *testing.T) {
	var got map[string]string
	if err := json.Unmarshal(MessageUpsert{MessageID: "m-1", MessageAuthor: "acct-1", AccountID: "acct-1"}.Data(), &got); err != nil {
		t.Fatal(err)
	}
	if got["account_id"] != "acct-1" || got["message_author"] != "acct-1" {
		t.Fatalf("data = %v, want account_id and message_author acct-1", got)
	}

	got = nil
	if err := json.Unmarshal(MessageUpsert{MessageID: "m-2", MessageAuthor: "AGENT"}.Data(), &got); err != nil {
		t.Fatal(err)
	}
	if _, has := got["account_id"]; has {
		t.Fatalf("data = %v, want no account_id on an agent row", got)
	}
}
