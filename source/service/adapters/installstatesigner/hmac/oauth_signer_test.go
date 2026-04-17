package hmac

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

func newOAuthSigner(t *testing.T) *OAuthSigner {
	t.Helper()
	s, err := NewOAuth([]byte("oauth-test-secret"))
	if err != nil {
		t.Fatalf("NewOAuth: %v", err)
	}
	return s
}

func TestNewOAuth_RejectsEmptySecret(t *testing.T) {
	if _, err := NewOAuth(nil); err == nil {
		t.Fatal("expected error for empty secret")
	}
}

func TestOAuthSignVerify_RoundTrip(t *testing.T) {
	s := newOAuthSigner(t)
	ctx := context.Background()
	want := output.OAuthStatePayload{
		UserID:         "user-1",
		OrganizationID: "org-7",
		Nonce:          "abc123",
		ExpiresAt:      time.Now().Add(15 * time.Minute),
	}
	tok, err := s.Sign(ctx, want)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	got, err := s.Verify(ctx, tok)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.UserID != want.UserID || got.Nonce != want.Nonce || got.OrganizationID != want.OrganizationID {
		t.Errorf("payload mismatch: got %+v want %+v", got, want)
	}
	if got.ExpiresAt.Unix() != want.ExpiresAt.Unix() {
		t.Errorf("expiresAt mismatch: got %v want %v", got.ExpiresAt, want.ExpiresAt)
	}
}

func TestOAuthVerify_ExpiredToken(t *testing.T) {
	s := newOAuthSigner(t)
	ctx := context.Background()
	tok, _ := s.Sign(ctx, output.OAuthStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(-time.Second),
	})
	if _, err := s.Verify(ctx, tok); err == nil {
		t.Fatal("expected expiry error")
	}
}

func TestOAuthVerify_TamperedPayload(t *testing.T) {
	s := newOAuthSigner(t)
	ctx := context.Background()
	tok, _ := s.Sign(ctx, output.OAuthStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	})
	parts := strings.SplitN(tok, ".", 2)
	tampered := parts[0] + "X." + parts[1]
	if _, err := s.Verify(ctx, tampered); err == nil {
		t.Fatal("expected signature mismatch")
	}
}

// TestOAuth_DomainSeparation: install-state and OAuth-state signers with the
// *same* secret still produce disjoint outputs. Forging one from the other
// must fail verification.
func TestOAuth_DomainSeparation(t *testing.T) {
	secret := []byte("shared-secret")
	install, _ := New(secret)
	oauth, _ := NewOAuth(secret)
	ctx := context.Background()

	instTok, _ := install.Sign(ctx, output.InstallStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	})
	if _, err := oauth.Verify(ctx, instTok); err == nil {
		t.Fatal("install token must not verify as OAuth")
	}

	oauthTok, _ := oauth.Sign(ctx, output.OAuthStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	})
	if _, err := install.Verify(ctx, oauthTok); err == nil {
		t.Fatal("OAuth token must not verify as install state")
	}
}
