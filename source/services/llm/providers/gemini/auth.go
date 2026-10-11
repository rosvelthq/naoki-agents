package gemini

import (
	"fmt"
	"net/http"
	"strings"
)

// AuthApplier attaches credentials to an outbound Gemini request.
type AuthApplier interface {
	Apply(req *http.Request) error
}

type apiKeyAuth struct {
	key string
}

func (a apiKeyAuth) Apply(req *http.Request) error {
	if a.key == "" {
		return fmt.Errorf("gemini: API key is required")
	}
	req.Header.Set("x-goog-api-key", a.key)
	return nil
}

type bearerAuth struct {
	token string
}

func (a bearerAuth) Apply(req *http.Request) error {
	if a.token == "" {
		return fmt.Errorf("gemini: bearer token is empty")
	}
	req.Header.Set("Authorization", "Bearer "+a.token)
	return nil
}

// TokenSourceAuth fetches a Bearer token per request (ADC / WIF / SA).
type TokenSourceAuth struct {
	TokenSource TokenSource
}

// TokenSource mirrors oauth2.TokenSource without importing it at the call site.
type TokenSource interface {
	Token() (*Token, error)
}

// Token is the subset of oauth2.Token we need.
type Token struct {
	AccessToken string
}

func (a TokenSourceAuth) Apply(req *http.Request) error {
	if a.TokenSource == nil {
		return fmt.Errorf("gemini: token source is required for regional auth")
	}
	tok, err := a.TokenSource.Token()
	if err != nil {
		return fmt.Errorf("gemini: token: %w", err)
	}
	if tok == nil || tok.AccessToken == "" {
		return fmt.Errorf("gemini: bearer token is empty")
	}
	req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	return nil
}

func authForProfile(cfg Config, profile EndpointProfile) (AuthApplier, error) {
	switch profile.Mode {
	case ModeRegional:
		if cfg.AccessToken != "" {
			return bearerAuth{token: cfg.AccessToken}, nil
		}
		if cfg.TokenSource != nil {
			return TokenSourceAuth{TokenSource: cfg.TokenSource}, nil
		}
		return nil, fmt.Errorf("gemini: regional mode requires AccessToken or TokenSource (ADC)")
	default:
		if strings.TrimSpace(cfg.APIKey) == "" {
			return nil, fmt.Errorf("gemini: API key is required")
		}
		return apiKeyAuth{key: cfg.APIKey}, nil
	}
}
