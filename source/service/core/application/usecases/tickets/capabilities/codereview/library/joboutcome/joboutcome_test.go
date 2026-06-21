package joboutcome_test

import (
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/tickets/capabilities/codereview/library/joboutcome"
	"naokiagents/service/core/domain/job"
)

func TestFromApplyPublish(t *testing.T) {
	st, _ := joboutcome.FromApplyPublish(errors.New("apply"), nil, nil, false, nil)
	if st != job.LogStatusFailed {
		t.Fatalf("apply: %v", st)
	}
	st, note := joboutcome.FromApplyPublish(nil, errors.New("pub"), nil, false, nil)
	if st != job.LogStatusSucceeded || note == "" {
		t.Fatalf("pub: %v %q", st, note)
	}
	st, note = joboutcome.FromApplyPublish(nil, nil, errors.New("fin"), false, nil)
	if st != job.LogStatusFailed || note == "" {
		t.Fatalf("finalize: %v %q", st, note)
	}
	st, note = joboutcome.FromApplyPublish(nil, nil, nil, true, errors.New("merge"))
	if st != job.LogStatusSucceeded || note == "" {
		t.Fatalf("merge: %v %q", st, note)
	}
}
