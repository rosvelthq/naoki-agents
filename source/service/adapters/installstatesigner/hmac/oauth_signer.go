package hmac

import (
	"context"
	stdhmac "crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/ports/output"
)

var _ output.OAuthStateSigner = (*OAuthSigner)(nil)

// OAuthSigner is the HMAC-SHA256 implementation of OAuthStateSigner. It
// mirrors Signer but uses a distinct secret and a distinct payload shape so
// the two flows (App install / user OAuth) cannot cross-forge each other.
type OAuthSigner struct {
	secret []byte
}

// NewOAuth returns an OAuthSigner. The secret must be non-empty — callers
// should fail service startup if the corresponding env var is missing.
func NewOAuth(secret []byte) (*OAuthSigner, error) {
	if len(secret) == 0 {
		return nil, errors.New("oauth-state HMAC secret is empty")
	}
	return &OAuthSigner{secret: secret}, nil
}

type oauthWire struct {
	UserID         string `json:"u"`
	OrganizationID string `json:"o"`
	Nonce          string `json:"n"`
	ExpiresAtUnix  int64  `json:"e"`
}

// Sign serialises payload and appends an HMAC tag. Format:
// `base64url(payload).base64url(mac)`.
func (s *OAuthSigner) Sign(_ context.Context, p output.OAuthStatePayload) (string, error) {
	body, err := json.Marshal(oauthWire{
		UserID:         p.UserID,
		OrganizationID: p.OrganizationID,
		Nonce:          p.Nonce,
		ExpiresAtUnix:  p.ExpiresAt.Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("marshal oauth state payload: %w", err)
	}
	encBody := base64.RawURLEncoding.EncodeToString(body)
	mac := s.tag(encBody)
	return encBody + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

// Verify decodes a token, checks the HMAC tag and the expiry, and returns the
// original payload. All failure modes return (nil, err) — callers must not
// distinguish between them in user-facing errors (avoid oracle behaviour).
func (s *OAuthSigner) Verify(_ context.Context, token string) (*output.OAuthStatePayload, error) {
	encBody, encMac, ok := strings.Cut(token, ".")
	if !ok {
		return nil, errors.New("invalid oauth state: missing separator")
	}
	gotMac, err := base64.RawURLEncoding.DecodeString(encMac)
	if err != nil {
		return nil, errors.New("invalid oauth state: bad mac encoding")
	}
	wantMac := s.tag(encBody)
	if !stdhmac.Equal(gotMac, wantMac) {
		return nil, errors.New("invalid oauth state: signature mismatch")
	}

	body, err := base64.RawURLEncoding.DecodeString(encBody)
	if err != nil {
		return nil, errors.New("invalid oauth state: bad payload encoding")
	}
	var w oauthWire
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, errors.New("invalid oauth state: bad payload json")
	}

	expiry := time.Unix(w.ExpiresAtUnix, 0)
	if time.Now().After(expiry) {
		return nil, errors.New("invalid oauth state: expired")
	}
	if w.UserID == "" || w.Nonce == "" {
		return nil, errors.New("invalid oauth state: missing required fields")
	}
	return &output.OAuthStatePayload{
		UserID:         w.UserID,
		OrganizationID: w.OrganizationID,
		Nonce:          w.Nonce,
		ExpiresAt:      expiry,
	}, nil
}

// tag computes the MAC of encBody. Separate from Signer.tag so the two signer
// instances' outputs can never collide even if a caller misconfigures secrets.
func (s *OAuthSigner) tag(encBody string) []byte {
	// Domain separator keeps the OAuth MAC disjoint from the install-state MAC
	// even if the same secret were mistakenly reused in both places.
	mac := stdhmac.New(sha256.New, s.secret)
	mac.Write([]byte("oauth:"))
	mac.Write([]byte(encBody))
	return mac.Sum(nil)
}
