package environments

import (
	"strings"
	"testing"
	"time"
)

func TestSessionTokenSigner_roundTrip(t *testing.T) {
	signer, err := NewSessionTokenSigner("test-environment-session-secret")
	if err != nil {
		t.Fatal(err)
	}
	const id = "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7a"
	const environmentID = "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7b"
	tok, err := signer.Mint(SessionTokenClaims{
		AccountID:     id,
		EnvironmentID: environmentID,
		ExpiresAt:     time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := signer.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.AccountID != id || claims.EnvironmentID != environmentID {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestSessionTokenSigner_rejectsWrongSecret(t *testing.T) {
	a, _ := NewSessionTokenSigner("secret-a")
	b, _ := NewSessionTokenSigner("secret-b")
	tok, err := a.Mint(SessionTokenClaims{
		AccountID:     "acct",
		EnvironmentID: "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7b",
		ExpiresAt:     time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Verify(tok); err == nil {
		t.Fatal("expected verify failure with different secret")
	}
}

func TestSessionTokenSigner_rejectsExpired(t *testing.T) {
	signer, err := NewSessionTokenSigner("test-environment-session-secret")
	if err != nil {
		t.Fatal(err)
	}
	tok, err := signer.Mint(SessionTokenClaims{
		AccountID:     "acct",
		EnvironmentID: "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7b",
		ExpiresAt:     time.Now().Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signer.Verify(tok); err == nil {
		t.Fatal("expected expired token to fail")
	}
}

func TestSessionTokenSigner_rejectsEmptySecret(t *testing.T) {
	if _, err := NewSessionTokenSigner(""); err == nil {
		t.Fatal("expected error for empty secret")
	}
	if _, err := NewSessionTokenSigner("   "); err == nil {
		t.Fatal("expected error for whitespace secret")
	}
}

func TestSessionTokenSigner_tokenHasNoJWTShape(t *testing.T) {
	signer, _ := NewSessionTokenSigner("test-environment-session-secret")
	tok, err := signer.Mint(SessionTokenClaims{
		AccountID:     "acct",
		EnvironmentID: "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7b",
		ExpiresAt:     time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(tok, ".") != 1 {
		t.Fatalf("expected single-dot HMAC token, got %q", tok)
	}
}

func TestPublicHost_singleLabelUnderWildcard(t *testing.T) {
	id := "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7b"
	got := PublicHost(10001, id, "localhost")
	want := "10001--" + id + ".environments.localhost"
	if got != want {
		t.Fatalf("PublicHost() = %q, want %q", got, want)
	}
	// exactly one label before the shared suffix: *.environments.localhost covers it
	label := strings.TrimSuffix(got, ".environments.localhost")
	if strings.Contains(label, ".") {
		t.Fatalf("expected single DNS label, got %q", label)
	}
}
