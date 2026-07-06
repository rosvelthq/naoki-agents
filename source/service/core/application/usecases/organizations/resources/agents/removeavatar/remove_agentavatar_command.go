package removeavatar

import "naokiagents/service/core/application/interfaces"

// Command removes an agent's avatar within the current organization. RBAC
// (agents:update) is enforced at the HTTP edge.
type Command struct {
	interfaces.UseCaseBaseCommand
	AgentID string
}
