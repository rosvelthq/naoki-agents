package installationevent

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
)

// Action mirrors the relevant subset of GitHub's `installation` event actions.
type Action string

const (
	ActionCreated                Action = "created"
	ActionDeleted                Action = "deleted"
	ActionSuspend                Action = "suspend"
	ActionUnsuspend              Action = "unsuspend"
	ActionNewPermissionsAccepted Action = "new_permissions_accepted"
)

// Command describes a normalized installation webhook payload. The webhook
// handler is responsible for translating the provider-native event into this
// shape before invoking Execute.
//
// Repositories are deliberately not carried: Naoki does not maintain a
// repos-per-installation cache. The "what repos can a user link" question is
// answered per-request via per-user OAuth (plan 07). The installation row is
// just the executional handle (which token to use), not a discovery surface.
type Command struct {
	interfaces.UseCaseBaseCommand
	Action       Action
	Provider     vcs.ProviderKind
	ExternalID   string
	AccountID    int64
	AccountLogin string
	AccountType  vcs.AccountType
	// DeliveryID is GitHub's X-GitHub-Delivery header — currently used only
	// for log correlation.
	DeliveryID string
}
