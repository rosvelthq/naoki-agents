package initialize

import "naokiagents/service/core/application/interfaces"

// Response is returned on successful enqueue.
type Response struct {
	interfaces.UseCaseBaseResponse
	JobID string
	// SetupID is the pending link the job advances; empty without setups.
	SetupID string
}
