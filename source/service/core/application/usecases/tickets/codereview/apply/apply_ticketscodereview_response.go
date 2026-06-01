package apply

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ReviewID      string
	EnqueuedJobID string
}
