package answer

import (
	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ToolResultMessageID string
	TurnID              string
	AgentID             string
	AgentName           string
	ToolCallID          string
	Events              sessionlib.Stream
}
