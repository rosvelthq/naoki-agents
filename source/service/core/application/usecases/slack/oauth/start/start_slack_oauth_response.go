package start

import "naokiagents/service/core/application/interfaces"

// Response is the Slack authorize URL the browser must redirect to. The frontend
// performs the redirect (typically in a popup).
type Response struct {
	interfaces.UseCaseBaseResponse
	RedirectURL string
}
