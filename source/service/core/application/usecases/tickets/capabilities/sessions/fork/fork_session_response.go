package fork

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	TicketID     string
	ChatThreadID string
	Name         string
	Branch       string
	HeadSHA      string
}
