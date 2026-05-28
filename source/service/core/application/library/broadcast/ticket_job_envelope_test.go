package broadcast

import (
	"encoding/json"
	"testing"

	"naokiagents/service/core/domain/broadcastenvelope"
)

func TestTicketJobUpdate_DataCamelCase(t *testing.T) {
	env := TicketJobUpdate{
		TicketIDs: []string{"t-1", "t-2"},
		JobID:     "j-1",
		JobKind:   "TICKETS_EVALUATION",
		Action:    ActionEnteringAgentLoop,
	}
	if env.Kind() != broadcastenvelope.KindTicketJobUpdate {
		t.Fatalf("kind = %q", env.Kind())
	}
	var data map[string]any
	if err := json.Unmarshal(env.Data(), &data); err != nil {
		t.Fatal(err)
	}
	if data["ticketId"] != nil {
		t.Fatalf("ticketId should not be in data: %v", data)
	}
	if data["jobId"] != "j-1" || data["action"] != ActionEnteringAgentLoop {
		t.Fatalf("data = %v", data)
	}
	ch := env.Channels()
	if len(ch) != 2 || ch[0] != "ticket:t-1" || ch[1] != "ticket:t-2" {
		t.Fatalf("channels = %v", ch)
	}
}

