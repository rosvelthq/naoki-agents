package complete

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	// AuthenticatedAccountID is the bearer account; it must equal the
	// account bound into the signed state.
	AuthenticatedAccountID string
	Code                   string
	State                  string
}
