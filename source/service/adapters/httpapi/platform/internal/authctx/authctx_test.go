package authctx_test

import (
	"context"
	"testing"

	"naokiagents/service/adapters/httpapi/platform/internal/authctx"
	"naokiagents/service/core/domain/auth"
)

func TestWithAccount_AndRetrieve(t *testing.T) {
	acct := &auth.Account{ID: "a-1", Name: "Alice", Email: "alice@example.com"}
	ctx := authctx.WithAccount(context.Background(), acct)

	got, ok := authctx.AccountFromContext(ctx)
	if !ok {
		t.Fatal("AccountFromContext returned ok=false, want true")
	}
	if got.ID != acct.ID {
		t.Errorf("ID = %q, want %q", got.ID, acct.ID)
	}
	if got.Name != acct.Name {
		t.Errorf("Name = %q, want %q", got.Name, acct.Name)
	}
	if got.Email != acct.Email {
		t.Errorf("Email = %q, want %q", got.Email, acct.Email)
	}
}

func TestAccountFromContext_Missing(t *testing.T) {
	got, ok := authctx.AccountFromContext(context.Background())
	if ok {
		t.Error("AccountFromContext returned ok=true for empty context, want false")
	}
	if got != nil {
		t.Errorf("account = %v, want nil", got)
	}
}
