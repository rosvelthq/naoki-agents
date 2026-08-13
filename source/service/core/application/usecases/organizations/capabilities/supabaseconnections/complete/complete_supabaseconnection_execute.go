package complete

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" || cmd.Code == "" || cmd.State == "" || u.secretKey == "" || u.keyID == "" {
		return Response{}, errors.New("account, code, state, and vault configuration are required")
	}
	hash := sha256.Sum256([]byte(cmd.State))
	state, verifier, err := u.repository.ConsumeOAuthState(ctx, hash[:], cmd.AccountID, u.secretKey)
	if err != nil {
		return Response{}, fmt.Errorf("consume supabase oauth state: %w", err)
	}
	tokens, err := u.client.ExchangeCode(ctx, output.SupabaseOAuthExchange{Code: cmd.Code, CodeVerifier: verifier, RedirectURI: u.redirectURI})
	if err != nil {
		return Response{}, fmt.Errorf("exchange supabase oauth code: %w", err)
	}
	state.DisplayName = "Supabase"
	if organizations, discoverErr := u.client.ListOrganizations(ctx, tokens.AccessToken); discoverErr == nil {
		names := make([]string, 0, len(organizations))
		for _, organization := range organizations {
			if name := strings.TrimSpace(organization.Name); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			state.DisplayName = strings.Join(names, ", ")
		}
	}
	var expiresAt *time.Time
	if tokens.ExpiresIn > 0 {
		value := u.now().Add(tokens.ExpiresIn)
		expiresAt = &value
	}
	connection, err := u.repository.SaveConnection(ctx, output.SupabaseConnectionTokens{State: state, Tokens: tokens, AccessKeyID: u.keyID, RefreshKeyID: u.keyID, ExpiresAt: expiresAt}, u.secretKey)
	if err != nil {
		return Response{}, fmt.Errorf("save supabase connection: %w", err)
	}
	return Response{Connection: connection, OrganizationID: state.OrganizationID, ReturnPath: state.ReturnPath}, nil
}
