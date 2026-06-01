package completeuseroauth

import "naokiagents/service/core/application/interfaces"

// Response is the identity record persisted after a successful OAuth
// exchange. Access tokens are never exposed through this response.
type Response struct {
	interfaces.UseCaseBaseResponse
	IdentityID     string
	Login          string
	ProviderUserID int64
	OrganizationID string // echoed back so the frontend can redirect to the right tenant view
}
