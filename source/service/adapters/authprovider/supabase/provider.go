package supabase

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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
	keys   map[string]*ecdsa.PublicKey
	client *http.Client
}

func New(cfg Config) (*Provider, error) {
	keys, err := fetchJWKS(cfg.BaseURL+"/auth/v1/.well-known/jwks.json", cfg.APIKey)
	if err != nil {
		return nil, fmt.Errorf("fetch JWKS: %w", err)
	}
	return &Provider{
		cfg:    cfg,
		keys:   keys,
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
