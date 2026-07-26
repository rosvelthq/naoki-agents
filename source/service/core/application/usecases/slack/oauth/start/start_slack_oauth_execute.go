package start

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" {
		return Response{}, errors.New("user id is required")
	}
	if cmd.OrganizationID == "" {
		return Response{}, errors.New("organization id is required")
	}

	nonce, err := randomNonce()
	if err != nil {
		return Response{}, fmt.Errorf("generate nonce: %w", err)
	}

	state, err := u.signer.Sign(ctx, output.OAuthStatePayload{
		UserID:         cmd.UserID,
		OrganizationID: cmd.OrganizationID,
		Nonce:          nonce,
		ExpiresAt:      u.now().Add(stateTTL),
	})
	if err != nil {
		return Response{}, fmt.Errorf("sign oauth state: %w", err)
	}

	return Response{RedirectURL: u.client.AuthorizeURL(state)}, nil
}

func randomNonce() (string, error) {
	b := make([]byte, nonceBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
