package static

import (
	"context"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

var _ output.AuthProvider = (*Provider)(nil)

const (
	defaultID    = "00000000-0000-0000-0000-000000000001"
	defaultName  = "Default User"
	defaultEmail = "mock-user@example.com"
)

type Provider struct {
	account *ports.Account
}

func New() *Provider {
	return &Provider{
		account: &ports.Account{
			ID:    defaultID,
			Name:  defaultName,
			Email: defaultEmail,
		},
	}
}

func (p *Provider) CurrentAccount(_ context.Context) (*ports.Account, error) {
	return p.account, nil
}
