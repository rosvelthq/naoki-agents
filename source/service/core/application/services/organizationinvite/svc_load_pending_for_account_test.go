package organizationinvite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/invite"
)

func TestLoadPendingForAccount_Success(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) {
			return &invite.InviteToken{
				Email:     "a@b.com",
				ExpiresAt: time.Now().Add(time.Hour),
			}, nil
		},
	}
	svc := organizationinvite.NewService(tokens)
	it, err := svc.LoadPendingForAccount(context.Background(), "tok", "A@B.COM")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if it.Email != "a@b.com" {
		t.Fatalf("email = %q", it.Email)
	}
}

func TestLoadPendingForAccount_EmailMismatchReturnsNotFound(t *testing.T) {
	tokens := &testutil.MockInviteTokenRepository{
		GetByTokenFn: func(_ context.Context, _ string) (*invite.InviteToken, error) {
			return &invite.InviteToken{
				Email:     "a@b.com",
				ExpiresAt: time.Now().Add(time.Hour),
			}, nil
		},
	}
	svc := organizationinvite.NewService(tokens)
	_, err := svc.LoadPendingForAccount(context.Background(), "tok", "other@b.com")
	if !errors.Is(err, invite.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
