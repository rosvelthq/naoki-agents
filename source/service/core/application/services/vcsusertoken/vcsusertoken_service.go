// Package vcsusertoken keeps a person's GitHub user token usable. GitHub user
// tokens (ghu_) expire after eight hours; the refresh token that comes with
// them is single use, so a renewal must be persisted before anything else
// reads the identity again.
package vcsusertoken

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// renewBefore renews a token that would expire mid-request.
const renewBefore = 2 * time.Minute

var _ interfaces.VCSUserTokenService = (*Service)(nil)

type Service struct {
	identities output.VCSUserIdentityRepository
	client     output.VCSUserOAuthClient
	now        func() time.Time
}

func NewService(identities output.VCSUserIdentityRepository, client output.VCSUserOAuthClient) *Service {
	return &Service{identities: identities, client: client, now: time.Now}
}

func (s *Service) AccessToken(ctx context.Context, accountID string) (string, error) {
	ident, err := s.load(ctx, accountID)
	if err != nil {
		return "", err
	}
	if s.live(ident.TokenExpiresAt) {
		return ident.AccessToken, nil
	}
	if ident.RefreshToken == "" || !s.live(ident.RefreshTokenExpiresAt) {
		return "", interfaces.ErrVCSUserNotConnected
	}

	tok, err := s.client.RefreshToken(ctx, ident.RefreshToken)
	if errors.Is(err, output.ErrVCSUserTokenRejected) {
		// Another request may have spent this refresh token first; its
		// renewal is already stored.
		if again, loadErr := s.load(ctx, accountID); loadErr == nil && again.AccessToken != ident.AccessToken && s.live(again.TokenExpiresAt) {
			return again.AccessToken, nil
		}
		return "", interfaces.ErrVCSUserNotConnected
	}
	if err != nil {
		return "", fmt.Errorf("refresh vcs user token: %w", err)
	}

	ident.AccessToken = tok.AccessToken
	ident.TokenExpiresAt = tok.TokenExpiresAt
	if tok.RefreshToken != "" {
		ident.RefreshToken = tok.RefreshToken
		ident.RefreshTokenExpiresAt = tok.RefreshTokenExpiresAt
	}
	if _, err := s.identities.Upsert(ctx, *ident); err != nil {
		// The old refresh token is spent: this request still works, the next
		// one after expiry asks the person to reconnect.
		slog.Warn("renewed vcs user token not stored", "account", accountID, "err", err)
		return tok.AccessToken, nil
	}
	slog.Info("renewed vcs user token", "account", accountID)
	return tok.AccessToken, nil
}

func (s *Service) load(ctx context.Context, accountID string) (*vcs.UserIdentity, error) {
	ident, err := s.identities.GetByAccount(ctx, accountID, vcs.ProviderGitHub)
	if err != nil {
		return nil, fmt.Errorf("load identity: %w", err)
	}
	if ident == nil {
		return nil, interfaces.ErrVCSUserNotConnected
	}
	return ident, nil
}

// live reports whether a token with this expiry still has room for a request;
// nil means the provider set no expiry.
func (s *Service) live(expiresAt *time.Time) bool {
	return expiresAt == nil || s.now().Add(renewBefore).Before(*expiresAt)
}
