package apply

import (
	"naokiagents/service/core/application/interfaces"
)

type Response struct {
	interfaces.UseCaseBaseResponse
}

type RecordResponse struct {
	interfaces.UseCaseBaseResponse
	EventID string
}
