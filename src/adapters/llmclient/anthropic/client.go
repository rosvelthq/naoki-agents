package anthropic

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

// anthropicVersion is the API version header required by Anthropic.
const anthropicVersion = "2023-06-01"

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

	system, apiMsgs := toAPIMessages(messages)

	maxTokens := opts.MaxTokens
	if maxTokens == 0 {
		maxTokens = c.ModelLimits(model).MaxOutput
	}

	req := messagesRequest{
		Model:     model,
		MaxTokens: maxTokens,
		System:    system,
		Messages:  apiMsgs,
		Stream:    false,
	}

	if len(tools) > 0 {
		req.Tools = toAPITools(tools)
	}

	if opts.Temperature != 0 {
		t := opts.Temperature
		req.Temperature = &t
	}

	body, err := json.Marshal(req)
	if err != nil {
		return ports.LLMResponse{}, fmt.Errorf("anthropic: marshal request: %w", err)
	}

	apiResp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (messagesResponse, error) {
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

var anthropicModelLimits = map[string]ports.ModelLimits{
	"claude-opus-4-20250514":    {ContextWindow: 200_000, MaxOutput: 32_768},
	"claude-sonnet-4-20250514":  {ContextWindow: 200_000, MaxOutput: 16_384},
	"claude-haiku-3-5-20241022": {ContextWindow: 200_000, MaxOutput: 8_192},
}

var defaultModelLimits = ports.ModelLimits{ContextWindow: 200_000, MaxOutput: 8_192}

// ModelLimits returns the context window and output limit for the given model.
func (c *Client) ModelLimits(model string) ports.ModelLimits {
	if model == "" {
		model = c.cfg.DefaultModel
	}
	if l, ok := anthropicModelLimits[model]; ok {
		return l
	}
	return defaultModelLimits
}

// doHTTPCall executes a single HTTP request against the Anthropic Messages API.
func (c *Client) doHTTPCall(ctx context.Context, body []byte) (messagesResponse, error) {
	url := c.cfg.BaseURL + "/v1/messages"

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return messagesResponse{}, fmt.Errorf("anthropic: create request: %w", err)
	}
	httpReq.Header.Set("x-api-key", c.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", anthropicVersion)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return messagesResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("anthropic: http request: %v", err),
			Err:     err,
		}
	}

	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return messagesResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("anthropic: read response: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)

		var apiErr apiError
		msg := string(respBody)
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("anthropic: API error %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
			if retry.IsPromptTooLong(apiErr.Error.Message) {
				class = retry.ClassContextTooLong
			}
		} else {
			msg = fmt.Sprintf("anthropic: unexpected status %d: %s", httpResp.StatusCode, msg)
		}

		return messagesResponse{}, &retry.Error{
			Class:      class,
			StatusCode: httpResp.StatusCode,
			Message:    msg,
			RetryAfter: retry.ParseRetryAfter(httpResp.Header.Get("Retry-After")),
		}
	}

	var result messagesResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return messagesResponse{}, fmt.Errorf("anthropic: unmarshal response: %w", err)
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
