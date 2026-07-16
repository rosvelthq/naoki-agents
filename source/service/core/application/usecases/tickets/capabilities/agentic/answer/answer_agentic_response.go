package answer

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ToolResultMessageID string
	AgentID             string
	AgentName           string
	ToolCallID          string
}
