package completeuseroauth

import "naokiagents/service/core/application/interfaces"

// Command carries the OAuth callback inputs. Code is GitHub's auth code;
// State is the signed token Naoki originally generated; AuthenticatedUserID
// is the Naoki account id from the auth middleware (must match state.UserID).
type Command struct {
	interfaces.UseCaseBaseCommand
	Code                string
	State               string
	AuthenticatedUserID string
}
