package start

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"

	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("account id is required")
	}
	if cmd.Name == "" {
		return Response{}, fmt.Errorf("mcp server name is required")
	}

	srv, err := u.servers.GetByName(ctx, cmd.Name)
	if err != nil {
		return Response{}, fmt.Errorf("get mcp server: %w", err)
	}
	if srv == nil {
		return Response{}, fmt.Errorf("mcp server %q not found", cmd.Name)
	}

	// Discover the authorization server (SSRF-guarded inside the adapter).
	discovery, err := u.client.Discover(ctx, srv.URL)
	if err != nil {
		return Response{}, fmt.Errorf("discover oauth: %w", err)
	}

	// Dynamic client registration when no client is pre-registered.
	clientID, err := u.client.Register(ctx, discovery, u.redirectURI)
	if err != nil {
		return Response{}, fmt.Errorf("register oauth client: %w", err)
	}

	verifier, challenge, err := newPKCE()
	if err != nil {
		return Response{}, fmt.Errorf("generate pkce: %w", err)
	}
	nonce, err := randomToken(nonceBytes)
	if err != nil {
		return Response{}, fmt.Errorf("generate nonce: %w", err)
	}

	state, err := u.signer.Sign(ctx, output.MCPOAuthStatePayload{
		AccountID:      cmd.AccountID,
		OrganizationID: cmd.OrganizationID,
		ProjectID:      cmd.ProjectID,
		ServerName:     cmd.Name,
		Nonce:          nonce,
		ExpiresAt:      u.now().Add(stateTTL),
	})
	if err != nil {
		return Response{}, fmt.Errorf("sign oauth state: %w", err)
	}

	// Persist the in-flight handshake server-side (PKCE verifier never
	// travels the browser).
	if err := u.store.BeginHandshake(ctx, cmd.OrganizationID, output.MCPHandshake{
		ServerID:     srv.ID,
		ClientID:     clientID,
		CodeVerifier: verifier,
		Discovery:    discovery.Raw,
	}); err != nil {
		return Response{}, fmt.Errorf("begin handshake: %w", err)
	}

	return Response{
		RedirectURL:         u.client.AuthorizeURL(discovery, clientID, state, challenge, u.redirectURI),
		AuthorizationServer: authServerHost(discovery.AuthorizationEndpoint),
	}, nil
}

// newPKCE returns a (verifier, S256 challenge) pair per RFC 7636.
func newPKCE() (string, string, error) {
	verifier, err := randomToken(48)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func authServerHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return u.Host
}
