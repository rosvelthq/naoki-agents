package enqueue

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	InboundID string
	MessageID string
	Delivery  string
}
