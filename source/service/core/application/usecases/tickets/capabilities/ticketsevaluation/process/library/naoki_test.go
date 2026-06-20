package library

import (
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	getticket "naokiagents/service/core/application/library/tools/namespaces/naoki/getticket"
	"naokiagents/service/core/ports/output"
)

func TestEvaluationNaokiToolsIncludeGetTicket(t *testing.T) {
	host := naoki.NewHost(ticketcontext.JobScope{
		OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-1",
	}, ticketcontext.Repos{Log: output.Discard})
	for _, tool := range naoki.NaokiTools(host) {
		if tool.Schema().Name == getticket.Name {
			return
		}
	}
	t.Fatal("expected naoki_get_ticket schema in evaluation naoki tools")
}
