package setavatar

import (
	"io"

	"naokiagents/service/core/application/interfaces"
)

// Command sets (creates or replaces) an agent's avatar within the current
// organization. AgentID identifies the agent; ActorAccountID is the uploader.
// RBAC (agents:update) is enforced at the HTTP edge (D-17).
type Command struct {
	interfaces.UseCaseBaseCommand
	ActorAccountID string
	AgentID        string
	ContentType    string
	Size           int64
	Content        io.Reader
}
