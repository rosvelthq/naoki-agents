package update

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ID            string
	Content       string
	AttachmentIDs []string
	Delivery      string
}
