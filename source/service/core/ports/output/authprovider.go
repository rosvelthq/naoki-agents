package output

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/auth"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrOTPInvalid         = errors.New("otp code invalid or expired")
	ErrOTPRateLimited     = errors.New("otp rate limited")
)

type AuthProvider interface {
	Signup(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	Login(ctx context.Context, creds auth.Credentials) (*auth.Session, error)
	RefreshToken(ctx context.Context, refreshToken string) (*auth.Session, error)
	Logout(ctx context.Context, accessToken string) error
	ValidateToken(ctx context.Context, token string) (*auth.Account, error)
	SendEmailOTP(ctx context.Context, email string) error
	VerifyEmailOTP(ctx context.Context, email, code string) (*auth.Session, error)
}
