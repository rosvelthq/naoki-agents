package tickets

import (
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestTicketDTOOrigin(t *testing.T) {
	encoded, err := json.Marshal(TicketDTO{Origin: OriginDTO(&ticket.Origin{ThreadID: "thread-1", Position: 9})})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"origin":{"threadId":"thread-1","position":9}`) {
		t.Fatalf("ticket dto = %s", encoded)
	}
	encoded, err = json.Marshal(TicketDTO{Origin: OriginDTO(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"origin":null`) {
		t.Fatalf("ticket dto without origin = %s", encoded)
	}
}
