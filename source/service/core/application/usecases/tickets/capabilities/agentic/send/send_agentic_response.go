package send

import (
	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

// Response acknowledges the accepted turn. The turn itself runs async
// server-side (D-16); replies land on the thread via realtime broadcast.
type Response struct {
	interfaces.UseCaseBaseResponse
	UserMessageID string
	TurnID        string
	AgentID       string
	AgentName     string
	Events        sessionlib.Stream
}
