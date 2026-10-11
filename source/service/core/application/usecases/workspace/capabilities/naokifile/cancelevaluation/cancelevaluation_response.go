package cancelevaluation

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Outcome interfaces.NaokifileOperationOutcome
}
