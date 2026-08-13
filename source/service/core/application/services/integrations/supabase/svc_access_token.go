package supabase

import (
	"context"
	"errors"
	"time"

	"naokiagents/service/core/ports/output"
)

const refreshSkew = 2 * time.Minute

func (s *service) accessToken(ctx context.Context, organizationID, connectionID string) (string, error) {
	snapshot, err := s.repository.ConnectionTokens(ctx, organizationID, connectionID, s.secretKey)
	if err != nil {
		return "", err
	}
	if snapshot.ExpiresAt == nil || time.Until(*snapshot.ExpiresAt) > refreshSkew {
		return snapshot.AccessToken, nil
	}
	if snapshot.RefreshToken == "" {
		return "", errors.New("supabase connection expired and cannot be refreshed")
	}
	tokens, err := s.client.RefreshToken(ctx, snapshot.RefreshToken)
	if err != nil {
		return "", err
	}
	var expiresAt *time.Time
	if tokens.ExpiresIn > 0 {
		value := time.Now().UTC().Add(tokens.ExpiresIn)
		expiresAt = &value
	}
	err = s.repository.SaveRefreshedConnectionTokens(ctx, organizationID, connectionID, snapshot.UpdatedAt, tokens, expiresAt, s.secretKey, s.keyID)
	if errors.Is(err, output.ErrSupabaseConnectionChanged) {
		// Another request won the CAS. Reload the authoritative token instead of
		// overwriting its rotated refresh token.
		fresh, reloadErr := s.repository.ConnectionTokens(ctx, organizationID, connectionID, s.secretKey)
		if reloadErr != nil {
			return "", reloadErr
		}
		return fresh.AccessToken, nil
	}
	if err != nil {
		return "", err
	}
	return tokens.AccessToken, nil
}
