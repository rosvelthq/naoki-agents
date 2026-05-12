package output

import (
	"context"

	"naokiagents/service/core/domain/invite"
)

type InviteTokenRepository interface {
	Create(ctx context.Context, token invite.InviteToken) error
	GetByToken(ctx context.Context, token string) (*invite.InviteToken, error)
	MarkUsed(ctx context.Context, token string, acceptedBy string) error
}
