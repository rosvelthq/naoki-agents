package start

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"naokiagents/service/core/domain/supabaseintegration"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.AccountID == "" || u.secretKey == "" || u.keyID == "" {
		return Response{}, errors.New("organization_id, account_id, and vault key configuration are required")
	}
	returnPath := cmd.ReturnPath
	if returnPath == "" {
		returnPath = "/settings/integrations"
	}
	if !strings.HasPrefix(returnPath, "/") || strings.HasPrefix(returnPath, "//") || strings.Contains(returnPath, "://") {
		return Response{}, errInvalidReturnPath
	}
	state, err := randomURLToken(32)
	if err != nil {
		return Response{}, err
	}
	verifier, err := randomURLToken(64)
	if err != nil {
		return Response{}, err
	}
	stateHash := sha256.Sum256([]byte(state))
	challengeHash := sha256.Sum256([]byte(verifier))
	intent := "create_connection"
	if cmd.ConnectionID != "" {
		intent = "reconnect"
	}
	row := supabaseintegration.OAuthState{OrganizationID: cmd.OrganizationID, AccountID: cmd.AccountID,
		ConnectionID: cmd.ConnectionID, Intent: intent, DisplayName: strings.TrimSpace(cmd.DisplayName),
		ReturnPath: returnPath, ExpiresAt: u.now().Add(10 * time.Minute)}
	if err := u.repository.CreateOAuthState(ctx, output.SupabaseOAuthStateInput{StateHash: stateHash[:], Verifier: verifier, VerifierEncryptionKey: u.secretKey, VerifierKeyID: u.keyID, State: row}); err != nil {
		return Response{}, err
	}
	challenge := base64.RawURLEncoding.EncodeToString(challengeHash[:])
	return Response{RedirectURL: u.client.AuthorizeURL(state, challenge)}, nil
}

func randomURLToken(size int) (string, error) {
	b := make([]byte, size)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
