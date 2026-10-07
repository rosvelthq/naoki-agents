package environments

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const environmentSessionAudience = "naoki-environment"

// SessionTokenClaims is the payload bound to one environment (all ports on that environment id).
type SessionTokenClaims struct {
	AccountID     string
	EnvironmentID string
	ExpiresAt     time.Time
	// PreviewTools is the signed opt-in (POST /open tools=1) that lets the proxy
	// inject the preview agent into this session's HTML documents. Tokens minted
	// before the field existed carry no flag and verify as false.
	PreviewTools bool
}

// SessionTokenSigner mints stateless HMAC tokens for browser environment sessions.
// The cookie value is not a Supabase JWT — it cannot authenticate API routes.
type SessionTokenSigner struct {
	secret []byte
}

// NewSessionTokenSigner fails when secret is empty.
func NewSessionTokenSigner(secret string) (*SessionTokenSigner, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil, errors.New("environment session secret is empty")
	}
	return &SessionTokenSigner{secret: []byte(secret)}, nil
}

type sessionTokenWire struct {
	Sub string `json:"sub"`
	EID string `json:"eid"`
	Aud string `json:"aud"`
	Exp int64  `json:"exp"`
	// Tls is the preview-tools opt-in; omitted when false so tokens without it
	// stay byte-identical to the previous format.
	Tls bool `json:"tls,omitempty"`
}

// Mint signs a short-lived environment-only session token.
func (s *SessionTokenSigner) Mint(claims SessionTokenClaims) (string, error) {
	if claims.AccountID == "" || claims.EnvironmentID == "" {
		return "", errors.New("environment session: missing subject or environment id")
	}
	exp := claims.ExpiresAt
	if exp.IsZero() {
		exp = time.Now().Add(time.Duration(EnvironmentAccessCookieMaxAge) * time.Second)
	}
	body, err := json.Marshal(sessionTokenWire{
		Sub: claims.AccountID,
		EID: claims.EnvironmentID,
		Aud: environmentSessionAudience,
		Exp: exp.Unix(),
		Tls: claims.PreviewTools,
	})
	if err != nil {
		return "", fmt.Errorf("environment session: marshal: %w", err)
	}
	encBody := base64.RawURLEncoding.EncodeToString(body)
	mac := s.tag(encBody)
	return encBody + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

// Verify checks the HMAC tag, expiry, audience, and returns claims.
func (s *SessionTokenSigner) Verify(token string) (SessionTokenClaims, error) {
	encBody, encMac, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok {
		return SessionTokenClaims{}, errors.New("environment session: invalid token")
	}
	gotMac, err := base64.RawURLEncoding.DecodeString(encMac)
	if err != nil {
		return SessionTokenClaims{}, errors.New("environment session: invalid token")
	}
	wantMac := s.tag(encBody)
	if !hmac.Equal(gotMac, wantMac) {
		return SessionTokenClaims{}, errors.New("environment session: invalid token")
	}
	body, err := base64.RawURLEncoding.DecodeString(encBody)
	if err != nil {
		return SessionTokenClaims{}, errors.New("environment session: invalid token")
	}
	var w sessionTokenWire
	if err := json.Unmarshal(body, &w); err != nil {
		return SessionTokenClaims{}, errors.New("environment session: invalid token")
	}
	if w.Aud != environmentSessionAudience || w.Sub == "" || w.EID == "" {
		return SessionTokenClaims{}, errors.New("environment session: invalid token")
	}
	exp := time.Unix(w.Exp, 0)
	if time.Now().After(exp) {
		return SessionTokenClaims{}, errors.New("environment session: expired")
	}
	return SessionTokenClaims{
		AccountID:     w.Sub,
		EnvironmentID: w.EID,
		ExpiresAt:     exp,
		PreviewTools:  w.Tls,
	}, nil
}

func (s *SessionTokenSigner) tag(encBody string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(encBody))
	return mac.Sum(nil)
}
