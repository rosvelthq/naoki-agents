package naoki

import (
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
)

func TestHost_EmptyScopeOK(t *testing.T) {
	h := NewHost(ticketcontext.JobScope{}, ticketcontext.Repos{})
	if h == nil {
		t.Fatal("expected host")
	}
}
