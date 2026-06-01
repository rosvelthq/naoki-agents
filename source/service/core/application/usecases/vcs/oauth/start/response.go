package startuseroauth

import "naokiagents/service/core/application/interfaces"

// Response is the GitHub OAuth authorize URL the browser must redirect to.
// The frontend is responsible for performing the redirect.
type Response struct {
	interfaces.UseCaseBaseResponse
	RedirectURL string
}
