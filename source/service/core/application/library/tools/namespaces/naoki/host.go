package naoki

import (
	"fmt"

	"naokiagents/service/core/application/library/ticketcontext"
	"naokiagents/service/core/application/library/tools/namespaces/naoki/naokihost"
)

type host struct {
	scope ticketcontext.JobScope
	repos ticketcontext.Repos
}

// NewHost binds job scope and repositories for one agent job run.
func NewHost(scope ticketcontext.JobScope, repos ticketcontext.Repos) naokihost.Host {
	if scope.OrganizationID == "" {
		panic(fmt.Sprintf("naoki host: %v", ticketcontext.ErrOrganizationIDRequired))
	}
	return &host{scope: scope, repos: repos}
}

func (h *host) OrganizationID() string { return h.scope.OrganizationID }

func (h *host) ProjectID() (string, bool) {
	return h.scope.ProjectID, h.scope.ProjectID != ""
}

func (h *host) PrimaryTicketID() (string, bool) {
	return h.scope.PrimaryTicketID, h.scope.PrimaryTicketID != ""
}

func (h *host) Repos() ticketcontext.Repos { return h.repos }
