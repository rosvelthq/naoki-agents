package send

import "naokiagents/service/core/application/interfaces"

// Response acknowledges the accepted turn. The turn itself runs async
// server-side (D-16); replies land on the thread via realtime broadcast.
type Response struct {
	interfaces.UseCaseBaseResponse
	UserMessageID string
	AgentID       string
	AgentName     string
}
