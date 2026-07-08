package start

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	// RedirectURL is the authorization-server URL the browser must visit.
	RedirectURL string
	// AuthorizationServer is the AS host shown to the user for explicit
	// consent before redirecting (confused-deputy mitigation).
	AuthorizationServer string
}
