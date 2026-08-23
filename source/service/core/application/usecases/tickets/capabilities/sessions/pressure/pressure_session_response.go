package pressure

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	Delivery     string
	UpdatedCount int
}
