package executed_test

import (
	"encoding/json"
	"testing"

	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
)

func TestDecodePayload_andAttemptID(t *testing.T) {
	raw, err := json.Marshal(execpayload.Payload{AttemptID: "att-1", AttemptStatus: "FAILED"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := execpayload.AttemptID(raw)
	if err != nil || id != "att-1" {
		t.Fatalf("id = %q err = %v", id, err)
	}
}
