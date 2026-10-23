package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/retry"
)

type Client struct {
	cfg      Config
	http     *http.Client
	retryCfg retry.Config
}

var _ output.LLMClient = (*Client)(nil)

func New(cfg Config) (*Client, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("anthropic: API key is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.anthropic.com"
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = "claude-sonnet-4-6"
	}
	if cfg.AnthropicVersion == "" {
		cfg.AnthropicVersion = "2023-06-01"
	}
	if cfg.DefaultMaxTokens == 0 {
		cfg.DefaultMaxTokens = 8192
	}
	return &Client{
		cfg:  cfg,
		http: retry.NewHTTPClient(0),
		retryCfg: retry.Config{
			MaxRetries: cfg.MaxRetries,
			BaseDelay:  cfg.RetryBaseDelay,
			MaxDelay:   cfg.RetryMaxDelay,
		},
	}, nil
}

func NewWithHTTPClient(cfg Config, httpClient *http.Client) (*Client, error) {
	c, err := New(cfg)
	if err != nil {
		return nil, err
	}
	c.http = httpClient
	return c, nil
}

func (c *Client) Complete(ctx context.Context, messages []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	ctx, cancel := withCallTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	model := c.resolveModel(opts.Model)
	maxTokens := opts.MaxTokens
	if maxTokens == 0 {
		maxTokens = c.defaultMaxTokens()
	}

	system, apiMsgs := toAPIMessages(messages)
	req := messagesRequest{
		Model:     model,
		Messages:  apiMsgs,
		MaxTokens: maxTokens,
		Stream:    false,
	}
	applyPromptCache(&req, system, opts.ReusablePrefix)
	if opts.Temperature != 0 {
		t := opts.Temperature
		req.Temperature = &t
	}

	body, err := json.Marshal(req)
	if err != nil {
		return output.LLMCompleteResult{}, fmt.Errorf("anthropic: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (messagesResponse, error) {
		return c.doHTTPCall(ctx, body)
	})
	if err != nil {
		return output.LLMCompleteResult{}, mapToSentinel(err)
	}
	return fromCompleteResponse(resp, model)
}

func (c *Client) SendMessage(
	ctx context.Context,
	msgs []output.LLMMessage,
	tools []output.ToolSchema,
	opts output.LLMSendOptions,
) (output.LLMSendResponse, error) {
	ctx, cancel := withCallTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	model := c.resolveModel(opts.Model)
	maxTokens := opts.MaxTokens
	if maxTokens == 0 {
		maxTokens = c.defaultMaxTokens()
	}

	system, apiMsgs := toAPIMessages(msgs)
	req := messagesRequest{
		Model:     model,
		Messages:  apiMsgs,
		Tools:     toAPITools(tools),
		MaxTokens: maxTokens,
		Stream:    false,
	}
	applyPromptCache(&req, system, opts.ReusablePrefix)
	if opts.Temperature != 0 {
		t := opts.Temperature
		req.Temperature = &t
	}

	body, err := json.Marshal(req)
	if err != nil {
		return output.LLMSendResponse{}, fmt.Errorf("anthropic: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (messagesResponse, error) {
		return c.doHTTPCall(ctx, body)
	})
	if err != nil {
		return output.LLMSendResponse{}, mapToSentinel(err)
	}
	result, err := fromSendResponse(resp, model)
	if err != nil {
		return output.LLMSendResponse{}, err
	}
	emitDegradedStream(opts.OnContentDelta, result.Content)
	return result, nil
}

func (c *Client) ModelLimits(string) output.ModelLimits {
	return output.ModelLimits{}
}

func (c *Client) resolveModel(override string) string {
	if override != "" {
		return override
	}
	return c.cfg.DefaultModel
}

func (c *Client) defaultMaxTokens() int {
	return c.cfg.DefaultMaxTokens
}

func (c *Client) doHTTPCall(ctx context.Context, body []byte) (messagesResponse, error) {
	url := c.cfg.BaseURL + "/v1/messages"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return messagesResponse{}, fmt.Errorf("anthropic: build request: %w", err)
	}
	httpReq.Header.Set("x-api-key", c.cfg.APIKey)
	httpReq.Header.Set("anthropic-version", c.cfg.AnthropicVersion)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return messagesResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("anthropic: http: %v", err),
			Err:     err,
		}
	}
	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return messagesResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("anthropic: read: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)
		msg := string(respBody)
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("anthropic: %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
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

func classifyErr(err error) retry.ErrorClass {
	var re *retry.Error
	if errors.As(err, &re) {
		return re.Class
	}
	return retry.ClassifyConnError(err)
}

func mapToSentinel(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var re *retry.Error
	if !errors.As(err, &re) {
		return errf(output.ErrLLMTransient, "anthropic: %v", err)
	}
	if re.Err != nil && (errors.Is(re.Err, context.Canceled) || errors.Is(re.Err, context.DeadlineExceeded)) {
		return re.Err
	}
	switch re.Class {
	case retry.ClassContextTooLong:
		return errf(output.ErrLLMContextTooLong, "%s", re.Error())
	case retry.ClassTransient, retry.ClassRateLimit, retry.ClassServerError, retry.ClassTimeout:
		return errf(output.ErrLLMTransient, "%s", re.Error())
	case retry.ClassUnauthorized:
		return errf(output.ErrLLMUnauthorized, "%s", re.Error())
	case retry.ClassBadRequest, retry.ClassNotFound, retry.ClassPermanent:
		return errf(output.ErrLLMPermanent, "%s", re.Error())
	default:
		return errf(output.ErrLLMPermanent, "%s", re.Error())
	}
}

func withCallTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		d = DefaultConfig().Timeout
	}
	return context.WithTimeout(ctx, d)
}
