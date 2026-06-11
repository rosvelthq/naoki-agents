package outboundping_test

import (
	"encoding/json"
	"testing"

	pingpayload "naokiagents/service/core/application/library/ticketeventappend/outboundping"
	"naokiagents/service/core/domain/outbound"
)

func TestDecodePayload(t *testing.T) {
	raw, err := json.Marshal(pingpayload.Payload{
		Template: string(outbound.TemplateReviewRequested),
		Channel:  "email",
		Status:   "succeeded",
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := pingpayload.DecodePayload(raw)
	if err != nil || p.Channel != "email" {
		t.Fatalf("payload = %+v err = %v", p, err)
	}
}
