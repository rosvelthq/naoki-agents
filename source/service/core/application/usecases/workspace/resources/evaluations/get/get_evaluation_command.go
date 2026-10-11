package get

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	interfaces.NaokifileScope
	EvaluationID string
}
