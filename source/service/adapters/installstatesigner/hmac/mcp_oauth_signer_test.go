package hmac

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

func TestMCPOAuthSigner_RoundTrip(t *testing.T) {
	s, err := NewMCPOAuth([]byte("secret-key-32-bytes-long-padding!!"))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	in := output.MCPOAuthStatePayload{
		AccountID: "acc", OrganizationID: "org", ProjectID: "prj",
		ServerName: "api", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	}
	tok, err := s.Sign(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Verify(ctx, tok)
	if err != nil {
		t.Fatal(err)
	}
	if out.AccountID != "acc" || out.ServerName != "api" || out.ProjectID != "prj" {
		t.Fatalf("round-trip mismatch: %+v", out)
	}
}

func TestMCPOAuthSigner_RejectsTamperAndExpiry(t *testing.T) {
	s, _ := NewMCPOAuth([]byte("secret-key-32-bytes-long-padding!!"))
	ctx := context.Background()

	// expired
	tok, _ := s.Sign(ctx, output.MCPOAuthStatePayload{AccountID: "a", ServerName: "x", Nonce: "n", ExpiresAt: time.Now().Add(-time.Second)})
	if _, err := s.Verify(ctx, tok); err == nil {
		t.Fatal("expected expired state to be rejected")
	}

	// tampered
	good, _ := s.Sign(ctx, output.MCPOAuthStatePayload{AccountID: "a", ServerName: "x", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute)})
	if _, err := s.Verify(ctx, good+"x"); err == nil {
		t.Fatal("expected tampered state to be rejected")
	}

	// wrong secret cannot forge
	other, _ := NewMCPOAuth([]byte("a-totally-different-secret-value!!"))
	if _, err := other.Verify(ctx, good); err == nil {
		t.Fatal("expected foreign secret to reject")
	}
}
