package create

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	ID           string
	Name         string
	TrackerAlias string
}
