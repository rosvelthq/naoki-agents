package library

import (
	"testing"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki"
	createrelation "naokiagents/service/core/application/library/tools/namespaces/naoki/createrelation"
	getticket "naokiagents/service/core/application/library/tools/namespaces/naoki/getticket"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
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

func TestEvaluationNaokiEvalToolsIncludeCreateRelation(t *testing.T) {
	host := naoki.NewEvalHost(ticketcontext.JobScope{
		OrganizationID: "org-a", ProjectID: "p-a", PrimaryTicketID: "t-1",
	}, ticketcontext.Repos{Log: output.Discard}, naoki.EvalDeps{DependencyAnalyzer: dependencyanalyzer.NewStub()})
	for _, tool := range naoki.NaokiEvalTools(host) {
		if tool.Schema().Name == createrelation.Name {
			return
		}
	}
	t.Fatal("expected naoki_create_relation in NaokiEvalTools")
}
