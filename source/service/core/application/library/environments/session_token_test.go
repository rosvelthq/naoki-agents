package environments

import (
	"encoding/base64"
	"encoding/json"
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
	got := PublicHost(id, "localhost")
	want := RouteHostLabel(id) + ".naoki.localhost"
	if got != want {
		t.Fatalf("PublicHost() = %q, want %q", got, want)
	}
	label := strings.TrimSuffix(got, ".naoki.localhost")
	if strings.Contains(label, ".") {
		t.Fatalf("expected single DNS label, got %q", label)
	}
}

func TestSessionTokenSigner_previewToolsRoundTrip(t *testing.T) {
	signer, _ := NewSessionTokenSigner("test-environment-session-secret")
	for _, tools := range []bool{false, true} {
		tok, err := signer.Mint(SessionTokenClaims{
			AccountID:     "acct",
			EnvironmentID: "01932f4a-8b2c-7d3e-9f1a-2b3c4d5e6f7b",
			ExpiresAt:     time.Now().Add(time.Hour),
			PreviewTools:  tools,
		})
		if err != nil {
			t.Fatal(err)
		}
		claims, err := signer.Verify(tok)
		if err != nil {
			t.Fatal(err)
		}
		if claims.PreviewTools != tools {
			t.Fatalf("PreviewTools = %v, want %v", claims.PreviewTools, tools)
		}
	}
}

// A token minted before the preview-tools flag existed (no "tls" key) still
// verifies, and reads as no tools.
func TestSessionTokenSigner_legacyTokenHasNoTools(t *testing.T) {
	signer, _ := NewSessionTokenSigner("test-environment-session-secret")
	body, _ := json.Marshal(map[string]any{
		"sub": "acct", "eid": "env", "aud": environmentSessionAudience, "exp": time.Now().Add(time.Hour).Unix(),
	})
	enc := base64.RawURLEncoding.EncodeToString(body)
	tok := enc + "." + base64.RawURLEncoding.EncodeToString(signer.tag(enc))
	claims, err := signer.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.PreviewTools {
		t.Fatal("legacy token must not carry preview tools")
	}
	// And a no-tools token today is byte-identical in shape: no "tls" key at all.
	fresh, _ := signer.Mint(SessionTokenClaims{AccountID: "acct", EnvironmentID: "env", ExpiresAt: time.Now().Add(time.Hour)})
	raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(fresh, ".")[0])
	if strings.Contains(string(raw), "tls") {
		t.Fatalf("no-tools token must omit the flag: %s", raw)
	}
}

// Flipping the flag in the payload without re-signing must fail verification.
func TestSessionTokenSigner_rejectsToolsTampering(t *testing.T) {
	signer, _ := NewSessionTokenSigner("test-environment-session-secret")
	tok, err := signer.Mint(SessionTokenClaims{AccountID: "acct", EnvironmentID: "env", ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	encBody, mac, _ := strings.Cut(tok, ".")
	raw, _ := base64.RawURLEncoding.DecodeString(encBody)
	var w map[string]any
	_ = json.Unmarshal(raw, &w)
	w["tls"] = true
	forged, _ := json.Marshal(w)
	if _, err := signer.Verify(base64.RawURLEncoding.EncodeToString(forged) + "." + mac); err == nil {
		t.Fatal("expected tampered tools flag to be rejected")
	}
}
