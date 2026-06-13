package payload_test

import (
	"testing"

	"naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/payload"
)

func TestDecodePayload_OK(t *testing.T) {
	raw := []byte(`{"installation_id":"1","repo_full_name":"o/r","pr_number":42,"ticket_id":"t-1"}`)
	p, err := payload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.PRNumber != 42 || p.TicketID != "t-1" {
		t.Fatalf("got %+v", p)
	}
}

func TestDecodePayload_missingInstall(t *testing.T) {
	_, err := payload.DecodePayload([]byte(`{"repo_full_name":"o/r","pr_number":1}`))
	if err == nil {
		t.Fatal("expected error")
	}
}
