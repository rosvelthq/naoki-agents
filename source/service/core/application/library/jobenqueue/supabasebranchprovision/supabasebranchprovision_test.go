package supabasebranchprovision_test

import (
	"naokiagents/service/core/application/library/jobenqueue/supabasebranchprovision"
	"testing"
)

func TestPayloadContainsOnlyAssignmentID(t *testing.T) {
	raw, err := (supabasebranchprovision.JobRequest{AssignmentID: "a"}).PayloadBytes()
	if err != nil || string(raw) != `{"assignment_id":"a"}` {
		t.Fatalf("payload=%s err=%v", raw, err)
	}
}
