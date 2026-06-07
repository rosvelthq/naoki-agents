package organizationinvite

import (
	"context"
	"fmt"
	"strings"
	"time"

	invitecommand "naokiagents/service/core/application/errors/invitecommand"
	"naokiagents/service/core/domain/invite"
)

func (s *service) LoadPendingForAccount(ctx context.Context, token, accountEmail string) (*invite.InviteToken, error) {
	if token == "" {
		return nil, fmt.Errorf("%w", invitecommand.ErrTokenRequired)
	}

	it, err := s.tokens.GetByToken(ctx, token)
	if err != nil {
		return nil, fmt.Errorf("get invite token: %w", err)
	}
	if it == nil {
		return nil, fmt.Errorf("%w", invite.ErrNotFound)
	}

	now := time.Now()
	if !it.IsPending(now) {
		if it.Used {
			return nil, fmt.Errorf("%w", invite.ErrAlreadyUsed)
		}
		return nil, fmt.Errorf("%w", invite.ErrExpired)
	}
	if !strings.EqualFold(accountEmail, it.Email) {
		// Same status as unknown token to avoid invite enumeration.
		return nil, fmt.Errorf("%w", invite.ErrNotFound)
	}

	return it, nil
}
