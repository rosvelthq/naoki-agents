package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"naokiagents/service/adapters/llmclient/retry"
	"naokiagents/service/core/ports/output"
)

// Client is the DeepSeek LLMClient adapter.
type Client struct {
	cfg      Config
	http     *http.Client
	retryCfg retry.Config
}

var _ output.LLMClient = (*Client)(nil)

// New constructs the adapter. APIKey is required.
func New(cfg Config) (*Client, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("deepseek: API key is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.deepseek.com"
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = "deepseek-v4-flash"
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
		retryCfg: retry.Config{
			MaxRetries: cfg.MaxRetries,
			BaseDelay:  cfg.RetryBaseDelay,
			MaxDelay:   cfg.RetryMaxDelay,
		},
	}, nil
}

// Complete sends a single-turn completion request and returns the first
// choice. Transient failures (connection, 429, 5xx, 408) are retried per
// [retry.Config]; permanent failures (400, 401, 403, 404) bubble up on
// the first attempt.
func (c *Client) Complete(ctx context.Context, messages []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	model := c.resolveModel(opts.Model)
	req := chatRequest{
		Model:    model,
		Messages: toAPIMessages(messages),
		Stream:   false,
		// v4-series models default to thinking mode; we want fast
		// structured output, not reasoning. Older models ignore this
		// field, so it's safe to always send.
		Thinking: thinkingDisabled,
	}
	if opts.Temperature != 0 {
		t := opts.Temperature
		req.Temperature = &t
	}
	if opts.MaxTokens != 0 {
		m := opts.MaxTokens
		req.MaxTokens = &m
	}

	body, err := json.Marshal(req)
	if err != nil {
		return output.LLMCompleteResult{}, fmt.Errorf("deepseek: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
		return c.doHTTPCall(ctx, body)
	})
	if err != nil {
		return output.LLMCompleteResult{}, err
	}
	return fromAPIResponse(resp, model)
}

func (c *Client) resolveModel(override string) string {
	if override != "" {
		return override
	}
	return c.cfg.DefaultModel
}

// doHTTPCall issues one request. Classification errors are returned as
// [*retry.Error] so the retry wrapper can branch on them.
func (c *Client) doHTTPCall(ctx context.Context, body []byte) (chatResponse, error) {
	url := c.cfg.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, fmt.Errorf("deepseek: build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("deepseek: http: %v", err),
			Err:     err,
		}
	}
	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("deepseek: read: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)
		msg := string(respBody)
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("deepseek: %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
			if retry.IsPromptTooLong(apiErr.Error.Message) {
				class = retry.ClassContextTooLong
			}
		} else {
			msg = fmt.Sprintf("deepseek: unexpected status %d: %s", httpResp.StatusCode, msg)
		}
		return chatResponse{}, &retry.Error{
			Class:      class,
			StatusCode: httpResp.StatusCode,
			Message:    msg,
			RetryAfter: retry.ParseRetryAfter(httpResp.Header.Get("Retry-After")),
		}
	}

	var result chatResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return chatResponse{}, fmt.Errorf("deepseek: unmarshal response: %w", err)
	}
	return result, nil
}

// classifyErr inspects an error and returns its ErrorClass.
func classifyErr(err error) retry.ErrorClass {
	var re *retry.Error
	if errors.As(err, &re) {
		return re.Class
	}
	return retry.ClassifyConnError(err)
}
