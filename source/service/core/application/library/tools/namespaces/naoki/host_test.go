package naoki

import (
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
)

func TestHost_OrganizationID_Required(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic for empty organization id")
		}
	}()

	_ = NewHost(ticketcontext.JobScope{}, ticketcontext.Repos{})
}
