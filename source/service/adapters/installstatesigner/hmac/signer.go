// Package hmac signs and verifies the GitHub App install `state` parameter
// using HMAC-SHA256. The token format is `base64url(payload).base64url(mac)`
// where payload is the JSON-encoded InstallStatePayload.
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

var _ output.InstallStateSigner = (*Signer)(nil)

// Signer is an HMAC-SHA256 backed implementation of InstallStateSigner.
// The same secret must be used by Sign and Verify; rotating it invalidates any
// in-flight install flows, which is acceptable because state is short-lived.
type Signer struct {
	secret []byte
}

// New returns a Signer. The secret must be non-empty (callers should fail
// startup if the corresponding env var is missing).
func New(secret []byte) (*Signer, error) {
	if len(secret) == 0 {
		return nil, errors.New("install-state HMAC secret is empty")
	}
	return &Signer{secret: secret}, nil
}

type wireFormat struct {
	UserID                   string `json:"u"`
	Nonce                    string `json:"n"`
	ExpiresAtUnix            int64  `json:"e"`
	InitiatingOrganizationID string `json:"o,omitempty"`
}

// Sign serialises payload and appends an HMAC tag.
func (s *Signer) Sign(_ context.Context, p output.InstallStatePayload) (string, error) {
	body, err := json.Marshal(wireFormat{
		UserID:                   p.UserID,
		Nonce:                    p.Nonce,
		ExpiresAtUnix:            p.ExpiresAt.Unix(),
		InitiatingOrganizationID: p.InitiatingOrganizationID,
	})
	if err != nil {
		return "", fmt.Errorf("marshal install state payload: %w", err)
	}
	encBody := base64.RawURLEncoding.EncodeToString(body)
	mac := s.tag(encBody)
	return encBody + "." + base64.RawURLEncoding.EncodeToString(mac), nil
}

// Verify decodes a token, checks the HMAC tag and the expiry, and returns the
// original payload. All failure modes return ("", err) — callers must not
// distinguish between them in user-facing errors (avoid oracle behaviour).
func (s *Signer) Verify(_ context.Context, token string) (*output.InstallStatePayload, error) {
	encBody, encMac, ok := strings.Cut(token, ".")
	if !ok {
		return nil, errors.New("invalid install state: missing separator")
	}
	gotMac, err := base64.RawURLEncoding.DecodeString(encMac)
	if err != nil {
		return nil, errors.New("invalid install state: bad mac encoding")
	}
	wantMac := s.tag(encBody)
	if !stdhmac.Equal(gotMac, wantMac) {
		return nil, errors.New("invalid install state: signature mismatch")
	}

	body, err := base64.RawURLEncoding.DecodeString(encBody)
	if err != nil {
		return nil, errors.New("invalid install state: bad payload encoding")
	}
	var w wireFormat
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, errors.New("invalid install state: bad payload json")
	}

	expiry := time.Unix(w.ExpiresAtUnix, 0)
	if time.Now().After(expiry) {
		return nil, errors.New("invalid install state: expired")
	}
	if w.UserID == "" || w.Nonce == "" {
		return nil, errors.New("invalid install state: missing required fields")
	}
	return &output.InstallStatePayload{
		UserID:                   w.UserID,
		Nonce:                    w.Nonce,
		ExpiresAt:                expiry,
		InitiatingOrganizationID: w.InitiatingOrganizationID,
	}, nil
}

func (s *Signer) tag(encBody string) []byte {
	mac := stdhmac.New(sha256.New, s.secret)
	mac.Write([]byte(encBody))
	return mac.Sum(nil)
}
