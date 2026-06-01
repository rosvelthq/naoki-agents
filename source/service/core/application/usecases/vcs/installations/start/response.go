package startinstall

import "naokiagents/service/core/application/interfaces"

// Response is the redirect URL to send the user to. The browser must follow
// this URL; GitHub renders the install consent screen and posts back to the
// configured callback when the user finishes.
type Response struct {
	interfaces.UseCaseBaseResponse
	RedirectURL string
}
