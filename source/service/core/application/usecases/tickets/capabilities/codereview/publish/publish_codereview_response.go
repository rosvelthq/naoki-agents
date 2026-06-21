package publish

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	MergeAttempted bool
	MergeErr       error
}
