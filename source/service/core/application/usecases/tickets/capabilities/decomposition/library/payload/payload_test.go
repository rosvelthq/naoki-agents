package payload_test

import (
	"testing"

	"naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library/payload"
)

func TestDecodePayload_OK(t *testing.T) {
	raw := []byte(`{"ticket_id":"t-1","evaluation_ref":"ev-1"}`)
	p, err := payload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.TicketID != "t-1" || p.EvaluationRef != "ev-1" {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_missingFields(t *testing.T) {
	if _, err := payload.DecodePayload([]byte(`{"ticket_id":"t-1"}`)); err == nil {
		t.Fatal("expected error")
	}
}
