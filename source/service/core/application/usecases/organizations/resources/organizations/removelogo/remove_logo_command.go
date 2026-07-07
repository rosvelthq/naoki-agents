package removelogo

import "naokiagents/service/core/application/interfaces"

// Command removes the current organization's logo. RBAC (organization:update)
// is enforced at the HTTP edge.
type Command struct {
	interfaces.UseCaseBaseCommand
}
