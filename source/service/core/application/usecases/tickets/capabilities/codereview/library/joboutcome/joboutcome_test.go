package joboutcome_test

import (
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/joboutcome"
	"naokiagents/service/core/domain/job"
)

func TestFromApplyPublish(t *testing.T) {
	st, _ := joboutcome.FromApplyPublish(errors.New("apply"), nil)
	if st != job.LogStatusFailed {
		t.Fatalf("apply: %v", st)
	}
	st, note := joboutcome.FromApplyPublish(nil, errors.New("pub"))
	if st != job.LogStatusSucceeded || note == "" {
		t.Fatalf("pub: %v %q", st, note)
	}
}
