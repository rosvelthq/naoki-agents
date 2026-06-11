package evaluated_test

import (
	"encoding/json"
	"testing"

	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
)

func TestDecodePayload(t *testing.T) {
	raw, err := json.Marshal(evalpayload.Payload{
		DisplayMessage:   "display",
		TechnicalMessage: "technical hello",
		Verdict:          "COMPLEX",
		Confidence:       90,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := evalpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Verdict != "COMPLEX" || p.Confidence != 90 {
		t.Fatalf("payload = %+v", p)
	}
	if got := evalpayload.TechnicalMessage(raw); got != "technical hello" {
		t.Fatalf("technical = %q", got)
	}
}
