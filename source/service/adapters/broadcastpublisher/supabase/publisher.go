// Package supabase implements output.BroadcastPublisher via Supabase Realtime broadcast.
package supabase

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/domain/broadcastenvelope"
	"naokiagents/service/core/ports/output"
)

const (
	broadcastPath  = "/realtime/v1/api/broadcast"
	defaultTimeout = 5 * time.Second
)

type Publisher struct {
	supabaseURL    string
	publishableKey string
	secretKey      string
	httpClient     *http.Client
}

var _ output.BroadcastPublisher = (*Publisher)(nil)

type Config struct {
	SupabaseURL    string
	PublishableKey string
	SecretKey      string
}

func New(cfg Config) (*Publisher, error) {
	if strings.TrimSpace(cfg.SupabaseURL) == "" {
		return nil, fmt.Errorf("broadcastpublisher/supabase: SupabaseURL is required")
	}
	if strings.TrimSpace(cfg.PublishableKey) == "" {
		return nil, fmt.Errorf("broadcastpublisher/supabase: PublishableKey is required")
	}
	if strings.TrimSpace(cfg.SecretKey) == "" {
		return nil, fmt.Errorf("broadcastpublisher/supabase: SecretKey is required")
	}
	return &Publisher{
		supabaseURL:    strings.TrimRight(strings.TrimSpace(cfg.SupabaseURL), "/"),
		publishableKey: strings.TrimSpace(cfg.PublishableKey),
		secretKey:      strings.TrimSpace(cfg.SecretKey),
		httpClient:     &http.Client{Timeout: defaultTimeout},
	}, nil
}

// supabaseBroadcastEntry is one Realtime REST row (JSON keys are Supabase API names).
type supabaseBroadcastEntry struct {
	Channel       string          `json:"topic"`
	Kind          string          `json:"event"`
	EnvelopeBytes json.RawMessage `json:"payload"`
	Private       bool            `json:"private"`
}

type supabaseBroadcastRequest struct {
	Entries []supabaseBroadcastEntry `json:"messages"`
}

func (p *Publisher) Publish(ctx context.Context, channel string, envelope broadcastenvelope.Envelope) error {
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		envelope.Data = json.RawMessage(`{}`)
	}
	envelopeBytes, err := json.Marshal(envelope)
	if err != nil {
		return fmt.Errorf("broadcastpublisher/supabase: marshal envelope: %w", err)
	}

	body, err := json.Marshal(supabaseBroadcastRequest{
		Entries: []supabaseBroadcastEntry{
			{
				Channel:       channel,
				Kind:          envelope.Kind,
				EnvelopeBytes: envelopeBytes,
				Private:       true,
			},
		},
	})
	if err != nil {
		return fmt.Errorf("broadcastpublisher/supabase: marshal broadcast request: %w", err)
	}

	url := p.supabaseURL + broadcastPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("broadcastpublisher/supabase: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.secretKey)
	req.Header.Set("apikey", p.secretKey)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("broadcastpublisher/supabase: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("broadcastpublisher/supabase: unexpected status %d: %s",
			resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	return nil
}
