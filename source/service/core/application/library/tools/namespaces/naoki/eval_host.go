package naoki

import (
	"fmt"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
)

// EvalDeps carries outbound services for evaluation write tools.
type EvalDeps struct {
	DependencyAnalyzer dependencyanalyzer.Service
}

type evalHost struct {
	scope ticketcontext.JobScope
	repos ticketcontext.Repos
	deps  EvalDeps
}

// NewEvalHost binds job scope, repositories, and write deps for evaluation tools.
func NewEvalHost(scope ticketcontext.JobScope, repos ticketcontext.Repos, deps EvalDeps) naokihost.EvalHost {
	if scope.OrganizationID == "" {
		panic(fmt.Sprintf("naoki eval host: %v", ticketcontext.ErrOrganizationIDRequired))
	}
	return &evalHost{scope: scope, repos: repos, deps: deps}
}

func (h *evalHost) OrganizationID() string { return h.scope.OrganizationID }

func (h *evalHost) ProjectID() (string, bool) {
	return h.scope.ProjectID, h.scope.ProjectID != ""
}

func (h *evalHost) PrimaryTicketID() (string, bool) {
	return h.scope.PrimaryTicketID, h.scope.PrimaryTicketID != ""
}

func (h *evalHost) Repos() ticketcontext.Repos { return h.repos }

func (h *evalHost) DependencyAnalyzer() dependencyanalyzer.Service {
	if h.deps.DependencyAnalyzer == nil {
		return dependencyanalyzer.NewStub()
	}
	return h.deps.DependencyAnalyzer
}
