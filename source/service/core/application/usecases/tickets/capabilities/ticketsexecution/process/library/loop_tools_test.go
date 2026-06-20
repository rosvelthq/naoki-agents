package library

import (
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	getticket "naokiagents/service/core/application/library/tools/namespaces/naoki/getticket"
	"naokiagents/service/core/ports/output"
)

func TestExecutionLoopToolsIncludesNaokiTools(t *testing.T) {
	host := naoki.NewHost(ticketcontext.JobScope{
		OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-1",
	}, ticketcontext.Repos{Log: output.Discard})
	tools := ExecutionLoopTools(nil, host, nil, nil)
	var found bool
	for _, tool := range tools {
		if tool.Schema().Name == getticket.Name {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected naoki_get_ticket in execution loop tools")
	}
}
