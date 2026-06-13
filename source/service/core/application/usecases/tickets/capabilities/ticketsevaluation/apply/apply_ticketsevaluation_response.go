package apply

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	EvaluationIDs  []string
	EnqueuedJobIDs []string
}
