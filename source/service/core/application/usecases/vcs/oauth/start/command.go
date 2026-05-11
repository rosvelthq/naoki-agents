package startuseroauth

import "naokiagents/service/core/application/interfaces"

// Command initiates the GitHub OAuth (user) flow. UserID is the Naoki account
// id of the currently-authenticated user; OrganizationID is the tenant from
// which the flow started — unlike the App install flow, this *is* scoped
// (plan 07 step 2) because the follow-up link action requires the same pair.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID         string
	OrganizationID string
}
