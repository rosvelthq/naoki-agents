package startinstall

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

const (
	stateTTL    = 15 * time.Minute
	nonceBytes  = 16
	installPath = "/apps/%s/installations/new"
)

// Config holds the static install URL inputs. AppSlug is the GitHub App's
// public slug (e.g. `naoki-staging`). BaseURL defaults to https://github.com.
type Config struct {
	AppSlug string
	BaseURL string
}

type UseCase struct {
	cfg    Config
	signer output.InstallStateSigner
	now    func() time.Time
}

func NewUseCase(cfg Config, signer output.InstallStateSigner) *UseCase {
	return &UseCase{cfg: cfg, signer: signer, now: time.Now}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.UserID == "" {
		return Response{}, errors.New("user id is required")
	}
	if u.cfg.AppSlug == "" {
		return Response{}, errors.New("github app slug is not configured")
	}

	nonce, err := randomNonce()
	if err != nil {
		return Response{}, fmt.Errorf("generate nonce: %w", err)
	}

	state, err := u.signer.Sign(ctx, output.InstallStatePayload{
		UserID:                   cmd.UserID,
		Nonce:                    nonce,
		ExpiresAt:                u.now().Add(stateTTL),
		InitiatingOrganizationID: cmd.InitiatingOrganizationID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("sign install state: %w", err)
	}

	base := u.cfg.BaseURL
	if base == "" {
		base = "https://github.com"
	}
	target, err := url.Parse(base)
	if err != nil {
		return Response{}, fmt.Errorf("invalid github base url: %w", err)
	}
	target.Path = fmt.Sprintf(installPath, u.cfg.AppSlug)
	q := target.Query()
	q.Set("state", state)
	target.RawQuery = q.Encode()

	return Response{RedirectURL: target.String()}, nil
}

func randomNonce() (string, error) {
	b := make([]byte, nonceBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
