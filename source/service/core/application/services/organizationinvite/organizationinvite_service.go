package organizationinvite

import (
	"context"

	"naokiagents/service/core/domain/invite"
	"naokiagents/service/core/ports/output"
)

// Service loads and validates organization invite tokens for token-scoped HTTP flows
// (preview, accept). Callers must still enforce account auth at the handler layer.
type Service interface {
	LoadPendingForAccount(ctx context.Context, token, accountEmail string) (*invite.InviteToken, error)
}

type service struct {
	tokens output.InviteTokenRepository
}

func NewService(tokens output.InviteTokenRepository) Service {
	return &service{tokens: tokens}
}
