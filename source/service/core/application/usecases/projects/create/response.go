package create

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ID           string
	Name         string
	TrackerAlias string
}
