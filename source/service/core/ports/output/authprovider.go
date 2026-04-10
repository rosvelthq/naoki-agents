package output

import (
	"context"

	"naokiagents/service/core/domain/auth"
)

type AuthProvider interface {
	Signup(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	Login(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	RefreshToken(ctx context.Context, refreshToken string) (*auth.Session, error)
	Logout(ctx context.Context, accessToken string) error
	ValidateToken(ctx context.Context, token string) (*auth.Account, error)
}
