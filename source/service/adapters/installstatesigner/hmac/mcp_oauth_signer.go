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

var _ output.MCPOAuthStateSigner = (*MCPOAuthSigner)(nil)

// MCPOAuthSigner signs the MCP OAuth `state`. It uses a distinct secret and a
// distinct domain-separation tag ("mcp-oauth:") so it can never cross-forge
// with the GitHub install/OAuth signers even under secret misconfiguration.
type MCPOAuthSigner struct {
	secret []byte
}

// NewMCPOAuth fails when secret is empty — callers should fail startup when
// the corresponding env var is missing.
func NewMCPOAuth(secret []byte) (*MCPOAuthSigner, error) {
	if len(secret) == 0 {
		return nil, errors.New("mcp-oauth-state HMAC secret is empty")
	}
	return &MCPOAuthSigner{secret: secret}, nil
}

type mcpOAuthWire struct {
	AccountID      string `json:"a"`
	OrganizationID string `json:"o"`
	ProjectID      string `json:"p"`
	ServerName     string `json:"s"`
	Nonce          string `json:"n"`
	ExpiresAtUnix  int64  `json:"e"`
}

func (s *MCPOAuthSigner) Sign(_ context.Context, p output.MCPOAuthStatePayload) (string, error) {
	body, err := json.Marshal(mcpOAuthWire{
		AccountID:      p.AccountID,
		OrganizationID: p.OrganizationID,
		ProjectID:      p.ProjectID,
		ServerName:     p.ServerName,
		Nonce:          p.Nonce,
		ExpiresAtUnix:  p.ExpiresAt.Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("marshal mcp oauth state: %w", err)
	}
	encBody := base64.RawURLEncoding.EncodeToString(body)
	return encBody + "." + base64.RawURLEncoding.EncodeToString(s.tag(encBody)), nil
}

func (s *MCPOAuthSigner) Verify(_ context.Context, token string) (*output.MCPOAuthStatePayload, error) {
	encBody, encMac, ok := strings.Cut(token, ".")
	if !ok {
		return nil, errors.New("invalid mcp oauth state: missing separator")
	}
	gotMac, err := base64.RawURLEncoding.DecodeString(encMac)
	if err != nil {
		return nil, errors.New("invalid mcp oauth state: bad mac encoding")
	}
	if !stdhmac.Equal(gotMac, s.tag(encBody)) {
		return nil, errors.New("invalid mcp oauth state: signature mismatch")
	}
	body, err := base64.RawURLEncoding.DecodeString(encBody)
	if err != nil {
		return nil, errors.New("invalid mcp oauth state: bad payload encoding")
	}
	var w mcpOAuthWire
	if err := json.Unmarshal(body, &w); err != nil {
		return nil, errors.New("invalid mcp oauth state: bad payload json")
	}
	expiry := time.Unix(w.ExpiresAtUnix, 0)
	if time.Now().After(expiry) {
		return nil, errors.New("invalid mcp oauth state: expired")
	}
	if w.AccountID == "" || w.ServerName == "" || w.Nonce == "" {
		return nil, errors.New("invalid mcp oauth state: missing required fields")
	}
	return &output.MCPOAuthStatePayload{
		AccountID:      w.AccountID,
		OrganizationID: w.OrganizationID,
		ProjectID:      w.ProjectID,
		ServerName:     w.ServerName,
		Nonce:          w.Nonce,
		ExpiresAt:      expiry,
	}, nil
}

func (s *MCPOAuthSigner) tag(encBody string) []byte {
	mac := stdhmac.New(sha256.New, s.secret)
	mac.Write([]byte("mcp-oauth:"))
	mac.Write([]byte(encBody))
	return mac.Sum(nil)
}
