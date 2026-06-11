package decomposed_test

import (
	"encoding/json"
	"testing"

	decomppayload "naokiagents/service/core/application/library/ticketeventappend/decomposed"
)

func TestDecodePayload(t *testing.T) {
	raw, err := json.Marshal(decomppayload.Payload{
		ParentTicketID: "p-1",
		ChildTicketIDs: []string{"c-1", "c-2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := decomppayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.ChildTicketIDs) != 2 {
		t.Fatalf("children = %v", p.ChildTicketIDs)
	}
}
