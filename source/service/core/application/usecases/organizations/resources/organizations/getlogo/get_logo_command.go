package getlogo

import "naokiagents/service/core/application/interfaces"

// Command reads the current organization's logo as a signed URL. Org comes from
// the request scope; RBAC (organization:read) is enforced at the HTTP edge.
type Command struct {
	interfaces.UseCaseBaseCommand
}
