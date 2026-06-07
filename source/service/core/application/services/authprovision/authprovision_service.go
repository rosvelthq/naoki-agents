package authprovision

import (
	"context"

	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/domain/auth"
	"naokiagents/service/core/ports/output"
)

// SessionResult carries session tokens plus the Naoki account id.
type SessionResult struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    int
	AccountID    string
}

// Service finalizes first-login provisioning for authenticated sessions.
type Service interface {
	FinalizeSession(ctx context.Context, session *auth.Session) (SessionResult, error)
}

type service struct {
	tx         output.TxManager
	accts      output.AccountRepository
	orgs       output.OrganizationRepository
	membership organizationmembership.Service
}

func NewService(
	tx output.TxManager,
	accts output.AccountRepository,
	orgs output.OrganizationRepository,
	membership organizationmembership.Service,
) Service {
	return &service{
		tx:         tx,
		accts:      accts,
		orgs:       orgs,
		membership: membership,
	}
}
