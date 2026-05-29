package joboutcome

import (
	"errors"
	"testing"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func TestFromApplyPublish(t *testing.T) {
	applyErr := errors.New("apply failed")
	pubErr := errors.New("publish failed")
	providerErr := &output.ProviderError{Err: errors.New("rate limit")}

	cases := []struct {
		name       string
		apply, pub error
		want       job.LogStatus
	}{
		{"ok", nil, nil, job.LogStatusSucceeded},
		{"apply", applyErr, nil, job.LogStatusFailed},
		{"publish", nil, pubErr, job.LogStatusFailed},
		{"provider", nil, providerErr, job.LogStatusUnworkable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, _ := FromApplyPublish(tc.apply, tc.pub)
			if status != tc.want {
				t.Fatalf("status = %q, want %q", status, tc.want)
			}
		})
	}
}
