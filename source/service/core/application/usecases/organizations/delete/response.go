package deleteorganization

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	Warning string // non-empty when active projects exist
}
