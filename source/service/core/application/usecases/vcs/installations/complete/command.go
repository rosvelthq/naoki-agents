package completeinstall

import "naokiagents/service/core/application/interfaces"

// Command carries the inputs of the install callback. State is the signed
// `state` value Naoki originally generated; ExternalID is GitHub's
// `installation_id` query parameter; AuthenticatedUserID is the Naoki account
// id of the user who is currently logged in (must match state.UserID).
type Command struct {
	interfaces.UseCaseBaseCommand
	State               string
	ExternalID          string
	AuthenticatedUserID string
}
