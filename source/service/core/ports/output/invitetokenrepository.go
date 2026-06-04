package output

import (
	"context"

	"naokiagents/service/core/domain/invite"
)

type InviteTokenRepository interface {
	Create(ctx context.Context, token invite.InviteToken) error
	GetByToken(ctx context.Context, token string) (*invite.InviteToken, error)
	ListPendingByOrganization(ctx context.Context, organizationID string) ([]invite.InviteToken, error)
	DeletePendingByID(ctx context.Context, organizationID, inviteID string) (bool, error)
	// MarkUsed atomically marks a token as used. Returns true if the token
	// was successfully claimed, false if it was already used.
	MarkUsed(ctx context.Context, token string, acceptedBy string) (bool, error)
}
