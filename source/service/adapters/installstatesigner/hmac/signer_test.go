package hmac

import (
	"context"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/ports/output"
)

func newSigner(t *testing.T) *Signer {
	t.Helper()
	s, err := New([]byte("test-secret-do-not-use"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s
}

func TestNew_RejectsEmptySecret(t *testing.T) {
	if _, err := New(nil); err == nil {
		t.Fatal("expected error for empty secret")
	}
}

func TestSignVerify_RoundTrip(t *testing.T) {
	s := newSigner(t)
	ctx := context.Background()
	want := output.InstallStatePayload{
		UserID:                   "user-1",
		Nonce:                    "abc123",
		ExpiresAt:                time.Now().Add(15 * time.Minute),
		InitiatingOrganizationID: "org-7",
	}
	tok, err := s.Sign(ctx, want)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	got, err := s.Verify(ctx, tok)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if got.UserID != want.UserID || got.Nonce != want.Nonce ||
		got.InitiatingOrganizationID != want.InitiatingOrganizationID {
		t.Errorf("payload mismatch: got %+v want %+v", got, want)
	}
	if got.ExpiresAt.Unix() != want.ExpiresAt.Unix() {
		t.Errorf("expiresAt mismatch: got %v want %v", got.ExpiresAt, want.ExpiresAt)
	}
}

func TestVerify_ExpiredToken(t *testing.T) {
	s := newSigner(t)
	ctx := context.Background()
	tok, _ := s.Sign(ctx, output.InstallStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(-time.Second),
	})
	if _, err := s.Verify(ctx, tok); err == nil {
		t.Fatal("expected expiry error")
	}
}

func TestVerify_TamperedPayload(t *testing.T) {
	s := newSigner(t)
	ctx := context.Background()
	tok, _ := s.Sign(ctx, output.InstallStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	})
	parts := strings.SplitN(tok, ".", 2)
	tampered := parts[0] + "X." + parts[1]
	if _, err := s.Verify(ctx, tampered); err == nil {
		t.Fatal("expected signature mismatch")
	}
}

func TestVerify_DifferentSecret(t *testing.T) {
	a, _ := New([]byte("secret-a"))
	b, _ := New([]byte("secret-b"))
	ctx := context.Background()
	tok, _ := a.Sign(ctx, output.InstallStatePayload{
		UserID: "u", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	})
	if _, err := b.Verify(ctx, tok); err == nil {
		t.Fatal("expected signature mismatch across secrets")
	}
}

func TestVerify_Malformed(t *testing.T) {
	s := newSigner(t)
	ctx := context.Background()
	for _, in := range []string{"", "no-dot", ".only-mac", "only-body."} {
		if _, err := s.Verify(ctx, in); err == nil {
			t.Errorf("expected error for %q", in)
		}
	}
}

func TestVerify_RejectsMissingFields(t *testing.T) {
	s := newSigner(t)
	ctx := context.Background()
	tok, _ := s.Sign(ctx, output.InstallStatePayload{
		UserID: "", Nonce: "n", ExpiresAt: time.Now().Add(time.Minute),
	})
	if _, err := s.Verify(ctx, tok); err == nil {
		t.Fatal("expected missing-field error")
	}
}
