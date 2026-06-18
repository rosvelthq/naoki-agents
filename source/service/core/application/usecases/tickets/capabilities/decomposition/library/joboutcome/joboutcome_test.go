package joboutcome_test

import (
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library/joboutcome"
	"naokiagents/service/core/domain/job"
)

func TestFromApply(t *testing.T) {
	st, note := joboutcome.FromApply(nil, false)
	if st != job.LogStatusSucceeded || note != "" {
		t.Fatalf("ok: %v %q", st, note)
	}
	st, note = joboutcome.FromApply(nil, true)
	if st != job.LogStatusSucceeded || note != joboutcome.FallbackExecutionNote {
		t.Fatalf("fallback: %v %q", st, note)
	}
	st, _ = joboutcome.FromApply(errors.New("boom"), false)
	if st != job.LogStatusFailed {
		t.Fatalf("err: %v", st)
	}
}
