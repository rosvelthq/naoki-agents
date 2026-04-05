package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
	"naokiagents/core/retry"
)

var _ output.LLMClient = (*Client)(nil)

type Client struct {
	cfg      Config
	http     *http.Client
	retryCfg retry.Config
}

func New(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		http: &http.Client{
			Timeout: cfg.Timeout,
		},
		retryCfg: retry.Config{
			MaxRetries: cfg.MaxRetries,
			BaseDelay:  cfg.RetryBaseDelay,
			MaxDelay:   cfg.RetryMaxDelay,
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

	body, err := json.Marshal(req)
	if err != nil {
		return ports.LLMResponse{}, fmt.Errorf("deepseek: marshal request: %w", err)
	}

	apiResp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
		return c.doHTTPCall(ctx, body)
	})
	if err != nil {
		return ports.LLMResponse{}, err
	}

	result, err := fromAPIResponse(apiResp)
	if err != nil {
		return ports.LLMResponse{}, err
	}
	result.Usage.CostUSD = computeCost(model, result.Usage)
	return result, nil
}

func (c *Client) resolveModel(override string) string {
	if override != "" {
		return override
	}
	return c.cfg.DefaultModel
}

// deepSeekModelLimits maps known DeepSeek models to their token limits.
// https://api-docs.deepseek.com/quick_start/pricing — 128k context as of 2025.
var deepSeekModelLimits = map[string]ports.ModelLimits{
	"deepseek-chat":     {ContextWindow: 128_000, MaxOutput: 8_192},
	"deepseek-reasoner": {ContextWindow: 128_000, MaxOutput: 8_192},
}

var defaultModelLimits = ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}

// ModelLimits returns the context window and output limit for the given model.
func (c *Client) ModelLimits(model string) ports.ModelLimits {
	if model == "" {
		model = c.cfg.DefaultModel
	}
	if l, ok := deepSeekModelLimits[model]; ok {
		return l
	}
	return defaultModelLimits
}

// doHTTPCall executes a single HTTP request against the DeepSeek API.
// It returns retry.Error for classified failures so the retry wrapper can
// make informed decisions.
func (c *Client) doHTTPCall(ctx context.Context, body []byte) (chatResponse, error) {
	url := c.cfg.BaseURL + "/chat/completions"

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, fmt.Errorf("deepseek: create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("deepseek: http request: %v", err),
			Err:     err,
		}
	}

	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("deepseek: read response: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)

		// Check for prompt-too-long in the error body.
		var apiErr apiError
		msg := string(respBody)
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("deepseek: API error %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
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
