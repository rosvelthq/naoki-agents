package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/mcpserver"
)

type ServerItem struct {
	Name          string
	URL           string
	Description   string
	Enabled       bool
	IsOrgScoped   bool
	IsAllProjects bool
	// Headers holds header keys with masked (empty) values — never
	// resolved cleartext.
	Headers map[string]string
	// ProjectIDs are the projects explicitly linked to this server.
	ProjectIDs []string
	// Status is the computed connection state.
	Status mcpserver.Status
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Servers []ServerItem
}
