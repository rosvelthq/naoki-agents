package getavatar

import "naokiagents/service/core/application/interfaces"

// Command reads an agent's avatar (signed URL) within the current organization.
// RBAC (agents:read) is enforced at the HTTP edge.
type Command struct {
	interfaces.UseCaseBaseCommand
	AgentID string
}
