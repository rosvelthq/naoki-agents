package cancelevaluation

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	interfaces.NaokifileOperationRequest
}
