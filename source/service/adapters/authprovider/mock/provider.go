package mock

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
)

var _ output.AuthProvider = (*Provider)(nil)

const (
	staticToken  = "naoki-dev-token"
	defaultID    = "00000000-0000-0000-0000-000000000001"
	defaultName  = "Default User"
	defaultEmail = "mock-user@example.com"
)

type Provider struct {
	token   string
	account *auth.Account
}

func New() *Provider {
	return &Provider{
		token: staticToken,
		account: &auth.Account{
			ID:    defaultID,
			Name:  defaultName,
			Email: defaultEmail,
		},
	}
}

func (p *Provider) Signup(_ context.Context, creds auth.Credentials) (*auth.Session, error) {
	return &auth.Session{
		AccessToken:  p.token,
		RefreshToken: "static-refresh",
		ExpiresIn:    3600,
		User:         *p.account,
	}, nil
}

func (p *Provider) Login(_ context.Context, creds auth.Credentials) (*auth.Session, error) {
	return &auth.Session{
		AccessToken:  p.token,
		RefreshToken: "static-refresh",
		ExpiresIn:    3600,
		User:         *p.account,
	}, nil
}

func (p *Provider) RefreshToken(_ context.Context, _ string) (*auth.Session, error) {
	return &auth.Session{
		AccessToken:  p.token,
		RefreshToken: "static-refresh",
		ExpiresIn:    3600,
		User:         *p.account,
	}, nil
}

func (p *Provider) Logout(_ context.Context, _ string) error {
	return nil
}

func (p *Provider) ValidateToken(_ context.Context, token string) (*auth.Account, error) {
	if token != p.token {
		return nil, fmt.Errorf("invalid token")
	}
	return p.account, nil
}

func (p *Provider) SendEmailOTP(_ context.Context, _ string) error {
	return nil
}

func (p *Provider) VerifyEmailOTP(_ context.Context, _, _ string) (*auth.Session, error) {
	return &auth.Session{
		AccessToken:  p.token,
		RefreshToken: "static-refresh",
		ExpiresIn:    3600,
		User:         *p.account,
	}, nil
}
