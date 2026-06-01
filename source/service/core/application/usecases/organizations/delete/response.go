package deleteorganization

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Warning string // non-empty when active projects exist
}
