package inspect

import "naokiagents/service/core/application/interfaces"

// ToolInfo is one tool advertised by the probed server.
type ToolInfo struct {
	Name        string
	Description string
}

// Response is the live probe result — nothing here is persisted.
type Response struct {
	interfaces.UseCaseBaseResponse
	Reachable bool
	Status    string
	Tools     []ToolInfo
	// Error carries a sanitized failure message when Reachable is false.
	Error string
}
