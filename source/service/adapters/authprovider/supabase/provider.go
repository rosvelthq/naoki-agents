package supabase

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

var _ output.AuthProvider = (*Provider)(nil)

type Config struct {
	BaseURL string // e.g. "http://127.0.0.1:54321"
	APIKey  string // publishable key for auth API calls
}

type Provider struct {
	cfg    Config
	keysMu sync.RWMutex
	keys   map[string]*ecdsa.PublicKey
	client *http.Client
}

func New(cfg Config) (*Provider, error) {
	// JWKS is loaded lazily on first token validation (see ensureKeys). That avoids
	// failing Bootstrap when Supabase Auth / Kong is briefly unavailable (e.g. 502
	// right after `supabase db reset`) and allows health checks to run without JWKS.
	return &Provider{
		cfg:    cfg,
		client: &http.Client{Timeout: 10 * time.Second},
	}, nil
}

func (p *Provider) authRequest(ctx context.Context, method, path string, body []byte) (*http.Request, error) {
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, p.cfg.BaseURL+path, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("apikey", p.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	return req, nil
}

// ensureKeys loads JWKS once (with retries) for validating JWT access tokens.
func (p *Provider) ensureKeys() error {
	p.keysMu.Lock()
	defer p.keysMu.Unlock()
	if len(p.keys) > 0 {
		return nil
	}

	jwksURL := p.cfg.BaseURL + "/auth/v1/.well-known/jwks.json"
	const maxAttempts = 30
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		keys, err := fetchJWKS(jwksURL, p.cfg.APIKey)
		if err == nil && len(keys) > 0 {
			p.keys = keys
			return nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("no usable keys in JWKS")
	}
	return fmt.Errorf("%w", lastErr)
}

func (p *Provider) readError(resp *http.Response) error {
	raw, _ := io.ReadAll(resp.Body)

	var errBody struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
		Msg              string `json:"msg"`
	}
	if json.Unmarshal(raw, &errBody) == nil {
		if errBody.ErrorDescription != "" {
			return fmt.Errorf("%s", errBody.ErrorDescription)
		}
		if errBody.Msg != "" {
			return fmt.Errorf("%s", errBody.Msg)
		}
		if errBody.Error != "" {
			return fmt.Errorf("%s", errBody.Error)
		}
	}
	return fmt.Errorf("auth %d: %s", resp.StatusCode, string(raw))
}
