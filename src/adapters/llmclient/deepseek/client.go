package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

var _ ports.LLMClient = (*Client)(nil)

type Client struct {
	cfg  Config
	http *http.Client
}

func New(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

func (c *Client) SendMessage(ctx context.Context, messages []ports.LLMMessage, tools []tool.Tool, opts ports.LLMOptions) (ports.LLMResponse, error) {
	model := c.resolveModel(opts.Model)
	req := chatRequest{
		Model:    model,
		Messages: toAPIMessages(messages, model),
		Stream:   false,
	}

	if len(tools) > 0 {
		req.Tools = toAPITools(tools)
	}

	if opts.Temperature != 0 {
		t := opts.Temperature
		req.Temperature = &t
	}
	if opts.MaxTokens != 0 {
		m := opts.MaxTokens
		req.MaxTokens = &m
	}

	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return ports.LLMResponse{}, err
	}

	return fromAPIResponse(resp)
}

func (c *Client) resolveModel(override string) string {
	if override != "" {
		return override
	}
	return c.cfg.DefaultModel
}

func (c *Client) doRequest(ctx context.Context, req chatRequest) (chatResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return chatResponse{}, fmt.Errorf("deepseek: marshal request: %w", err)
	}

	url := c.cfg.BaseURL + "/chat/completions"

	var lastErr error
	for attempt := 0; attempt <= c.cfg.MaxRetries; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(1<<uint(attempt-1)) * time.Second
			select {
			case <-ctx.Done():
				return chatResponse{}, ctx.Err()
			case <-time.After(backoff):
			}
		}

		httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return chatResponse{}, fmt.Errorf("deepseek: create request: %w", err)
		}
		httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
		httpReq.Header.Set("Content-Type", "application/json")

		httpResp, err := c.http.Do(httpReq)
		if err != nil {
			lastErr = fmt.Errorf("deepseek: http request: %w", err)
			continue
		}

		respBody, err := io.ReadAll(httpResp.Body)
		httpResp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("deepseek: read response: %w", err)
			continue
		}

		// Write request and response to llm_trace.log for debugging.
		// TODO: Remove this before production.
		llmTracePath := "/Users/me/src/naoki-dist/assets/logs/out.log"
		if f, openErr := os.OpenFile(llmTracePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644); openErr == nil {
			entry := fmt.Sprintf("\n=== %s ===\nREQUEST:\n%s\nRESPONSE (status %d):\n%s\n",
				time.Now().UTC().Format(time.RFC3339), body, httpResp.StatusCode, respBody)
			_, _ = f.WriteString(entry)
			_ = f.Close()
		}

		if httpResp.StatusCode == http.StatusTooManyRequests || httpResp.StatusCode >= 500 {
			lastErr = fmt.Errorf("deepseek: server error %d: %s", httpResp.StatusCode, string(respBody))
			continue
		}

		if httpResp.StatusCode != http.StatusOK {
			var apiErr apiError
			if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
				return chatResponse{}, fmt.Errorf("deepseek: API error %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
			}
			return chatResponse{}, fmt.Errorf("deepseek: unexpected status %d: %s", httpResp.StatusCode, string(respBody))
		}

		var result chatResponse
		if err := json.Unmarshal(respBody, &result); err != nil {
			return chatResponse{}, fmt.Errorf("deepseek: unmarshal response: %w", err)
		}

		return result, nil
	}

	return chatResponse{}, fmt.Errorf("deepseek: request failed after %d retries: %w", c.cfg.MaxRetries, lastErr)
}
