package reviewed_test

import (
	"encoding/json"
	"testing"

	reviewpayload "naokiagents/service/core/application/library/ticketeventappend/reviewed"
	"naokiagents/service/core/domain/codereview"
)

func TestDecodePayload(t *testing.T) {
	raw, err := json.Marshal(reviewpayload.Payload{
		Message: "review",
		Verdict: string(codereview.VerdictReject),
		Score:   20,
	})
	if err != nil {
		t.Fatal(err)
	}
	p, err := reviewpayload.DecodePayload(raw)
	if err != nil || p.Verdict != string(codereview.VerdictReject) {
		t.Fatalf("payload = %+v err = %v", p, err)
	}
}
