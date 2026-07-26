package complete

import "naokiagents/service/core/application/interfaces"

// Response reports the connected workspace/channel for UI confirmation. The
// webhook URL is never returned.
type Response struct {
	interfaces.UseCaseBaseResponse
	OrganizationID string
	TeamName       string
	ChannelName    string
}
