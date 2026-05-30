package apply

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	EvaluationIDs  []string
	EnqueuedJobIDs []string
}
