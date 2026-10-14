package sessions

import (
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/domain/ticket"
)

func TestSessionDTOOrigin(t *testing.T) {
	encoded, err := json.Marshal(SessionDTO{Origin: originDTO(&ticket.Origin{ThreadID: "thread-1", Position: 9})})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"origin":{"threadId":"thread-1","position":9}`) {
		t.Fatalf("session dto = %s", encoded)
	}
	encoded, err = json.Marshal(SessionDTO{Origin: originDTO(nil)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"origin":null`) {
		t.Fatalf("session dto without origin = %s", encoded)
	}
}
