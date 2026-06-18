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
		Verdict:          "DECOMPOSE",
		Effort:           "HEAVY",
		Confidence:       90,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := evalpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Verdict != "DECOMPOSE" || p.Effort != "HEAVY" || p.Confidence != 90 {
		t.Fatalf("payload = %+v", p)
	}
	if got := evalpayload.TechnicalMessage(raw); got != "technical hello" {
		t.Fatalf("technical = %q", got)
	}
}

func TestDecodePayload_LegacyFields(t *testing.T) {
	raw := []byte(`{"verdict":"COMPLEX","complexity":"STANDARD","confidence":80}`)
	p, err := evalpayload.DecodePayload(raw)
	if err != nil {
		t.Fatal(err)
	}
	if p.Verdict != "DECOMPOSE" {
		t.Fatalf("verdict = %q", p.Verdict)
	}
	if p.Effort != "MODERATE" {
		t.Fatalf("effort = %q", p.Effort)
	}
}
