package setlogo

import (
	"io"

	"naokiagents/service/core/application/interfaces"
)

// Command sets (creates or replaces) the current organization's logo. Org comes
// from the request scope; ActorAccountID is the uploader for audit. RBAC
// (organization:update) is enforced at the HTTP edge (D-18).
type Command struct {
	interfaces.UseCaseBaseCommand
	ActorAccountID string
	ContentType    string
	Size           int64
	Content        io.Reader
}
