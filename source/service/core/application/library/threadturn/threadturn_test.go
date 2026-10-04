package threadturn_test

import (
	"testing"

	"naokiagents/service/core/application/library/threadturn"
	"naokiagents/services/conversations"
)

func TestStatus(t *testing.T) {
	for _, tt := range []struct {
		reason string
		failed bool
		want   conversations.TurnStatus
	}{
		{"DONE", false, conversations.TurnCompleted},
		{"BUDGET_ITERATIONS", false, conversations.TurnCompleted},
		{"INTERRUPTED", false, conversations.TurnInterrupted},
		{"PROVIDER_ERROR", false, conversations.TurnFailed},
		{"DONE", true, conversations.TurnFailed},
	} {
		if got := threadturn.Status(tt.reason, tt.failed); got != tt.want {
			t.Errorf("Status(%q, %v) = %q, want %q", tt.reason, tt.failed, got, tt.want)
		}
	}
}
