package get

import "naokiagents/service/core/application/interfaces"

// Command reads an account avatar as a signed URL. AccountID is the target
// account; any authenticated caller may read any account's avatar (D-16).
type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
}
