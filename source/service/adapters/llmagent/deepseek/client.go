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

// Client is the DeepSeek LLMAgent adapter.
type Client struct {
	cfg      Config
	http     *http.Client
	retryCfg retry.Config
}

var _ output.LLMAgent = (*Client)(nil)

// New constructs the adapter. APIKey is required.
func New(cfg Config) (*Client, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("deepseek llmagent: API key is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.deepseek.com"
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = "deepseek-v4-pro"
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

// NewWithHTTPClient is a test seam — the unit tests hand in a stub
// http.Client so the adapter can be exercised without the network.
func NewWithHTTPClient(cfg Config, httpClient *http.Client) (*Client, error) {
	c, err := New(cfg)
	if err != nil {
		return nil, err
	}
	c.http = httpClient
	return c, nil
}

// SendMessage submits one turn of the conversation to the provider.
// Transient failures are retried per [retry.Config]; permanent failures
// surface mapped to the [output.ErrLLM*] sentinels.
func (c *Client) SendMessage(
	ctx context.Context,
	msgs []output.LLMMessage,
	tools []output.ToolSchema,
	opts output.LLMAgentOptions,
) (output.LLMAgentResponse, error) {
	model := c.resolveModel(opts.Model)
	req := chatRequest{
		Model:    model,
		Messages: toAPIMessages(msgs),
		Tools:    toAPITools(tools),
		Stream:   false,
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
		return output.LLMAgentResponse{}, fmt.Errorf("deepseek llmagent: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
		return c.doHTTPCall(ctx, body)
	})
	if err != nil {
		return output.LLMAgentResponse{}, mapToSentinel(err)
	}
	return fromAPIResponse(resp, model)
}

// ModelLimits returns per-model caps from the static table; unknown
// models return a zero-value ModelLimits so the loop falls back to its
// own conservative default.
func (c *Client) ModelLimits(model string) output.ModelLimits {
	if model == "" {
		model = c.cfg.DefaultModel
	}
	l, ok := modelLimitsTable[model]
	if !ok {
		return output.ModelLimits{}
	}
	return output.ModelLimits{
		ContextWindow: l.contextWindow,
		MaxOutput:     l.maxOutput,
	}
}

func (c *Client) resolveModel(override string) string {
	if override != "" {
		return override
	}
	return c.cfg.DefaultModel
}

func (c *Client) doHTTPCall(ctx context.Context, body []byte) (chatResponse, error) {
	url := c.cfg.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, fmt.Errorf("deepseek llmagent: build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("deepseek llmagent: http: %v", err),
			Err:     err,
		}
	}
	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("deepseek llmagent: read: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)
		msg := string(respBody)
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("deepseek llmagent: %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
			if retry.IsPromptTooLong(apiErr.Error.Message) {
				class = retry.ClassContextTooLong
			}
		} else {
			msg = fmt.Sprintf("deepseek llmagent: unexpected status %d: %s", httpResp.StatusCode, msg)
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
		return chatResponse{}, fmt.Errorf("deepseek llmagent: unmarshal response: %w", err)
	}
	return result, nil
}

func classifyErr(err error) retry.ErrorClass {
	var re *retry.Error
	if errors.As(err, &re) {
		return re.Class
	}
	return retry.ClassifyConnError(err)
}

// mapToSentinel translates a final retry error to one of the [output.ErrLLM*]
// sentinels so the loop can branch with errors.Is.
func mapToSentinel(err error) error {
	var re *retry.Error
	if !errors.As(err, &re) {
		return errf(output.ErrLLMTransient, "deepseek llmagent: %v", err)
	}
	switch re.Class {
	case retry.ClassContextTooLong:
		return errf(output.ErrLLMContextTooLong, "%s", re.Error())
	case retry.ClassTransient, retry.ClassRateLimit, retry.ClassServerError, retry.ClassTimeout:
		return errf(output.ErrLLMTransient, "%s", re.Error())
	case retry.ClassUnauthorized, retry.ClassBadRequest, retry.ClassNotFound, retry.ClassPermanent:
		return errf(output.ErrLLMPermanent, "%s", re.Error())
	default:
		return errf(output.ErrLLMPermanent, "%s", re.Error())
	}
}
