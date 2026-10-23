package openai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"naokiagents/service/adapters/llmclient/openaicompat"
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
		return nil, errors.New("openai: API key is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.openai.com/v1"
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = "gpt-4o"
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
	req := chatRequest{
		Model:    model,
		Messages: toAPIMessages(messages),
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
		return output.LLMCompleteResult{}, fmt.Errorf("openai: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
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
	streaming := opts.OnContentDelta != nil || opts.OnToolCallStarted != nil
	req := chatRequest{
		Model:    model,
		Messages: toAPIMessages(msgs),
		Tools:    toAPITools(tools),
		Stream:   streaming,
	}
	if streaming {
		req.StreamOptions = openaicompat.UsageStreamOptions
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
		return output.LLMSendResponse{}, fmt.Errorf("openai: marshal: %w", err)
	}

	var resp chatResponse
	if streaming {
		resp, err = retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
			return c.doStreamHTTPCall(ctx, body, opts.OnContentDelta, opts.OnToolCallStarted)
		})
	} else {
		resp, err = retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
			return c.doHTTPCall(ctx, body)
		})
	}
	if err != nil {
		return output.LLMSendResponse{}, mapToSentinel(err)
	}
	return fromSendResponse(resp, model)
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

func (c *Client) doHTTPCall(ctx context.Context, body []byte) (chatResponse, error) {
	url := c.cfg.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, fmt.Errorf("openai: build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("openai: http: %v", err),
			Err:     err,
		}
	}
	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("openai: read: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)
		msg := string(respBody)
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("openai: %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
			if retry.IsPromptTooLong(apiErr.Error.Message) || apiErr.Error.Code == "context_length_exceeded" {
				class = retry.ClassContextTooLong
			}
		} else {
			msg = fmt.Sprintf("openai: unexpected status %d: %s", httpResp.StatusCode, msg)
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
		return chatResponse{}, fmt.Errorf("openai: unmarshal response: %w", err)
	}
	return result, nil
}

func (c *Client) doStreamHTTPCall(ctx context.Context, body []byte, onDelta func(string), onToolStart func(id, name string)) (chatResponse, error) {
	url := c.cfg.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, fmt.Errorf("openai: build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("openai: http: %v", err),
			Err:     err,
		}
	}
	httpResp.Body = retry.WithStreamIdleTimeout(httpResp.Body, 0)
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(httpResp.Body)
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)
		msg := string(respBody)
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("openai: %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Type)
			if retry.IsPromptTooLong(apiErr.Error.Message) || apiErr.Error.Code == "context_length_exceeded" {
				class = retry.ClassContextTooLong
			}
		} else {
			msg = fmt.Sprintf("openai: unexpected status %d: %s", httpResp.StatusCode, msg)
		}
		return chatResponse{}, &retry.Error{
			Class:      class,
			StatusCode: httpResp.StatusCode,
			Message:    msg,
			RetryAfter: retry.ParseRetryAfter(httpResp.Header.Get("Retry-After")),
		}
	}

	wrapped := openaicompat.StreamCallbacks{
		OnContentDelta: func(delta string) error {
			if onDelta != nil {
				onDelta(delta)
			}
			return nil
		},
		OnToolCallStarted: func(id, name string) error {
			if onToolStart != nil {
				onToolStart(id, name)
			}
			return nil
		},
	}
	parsed, err := openaicompat.ParseChatCompletionStream(httpResp.Body, wrapped)
	if err != nil {
		return chatResponse{}, fmt.Errorf("openai: stream: %w", err)
	}
	return fromCompatResponse(parsed), nil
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
		return errf(output.ErrLLMTransient, "openai: %v", err)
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
	}
	// No status: the request never got an answer from the provider.
	if re.StatusCode == 0 {
		return errf(output.ErrLLMUnreachable, "%s", re.Error())
	}
	return errf(output.ErrLLMPermanent, "%s", re.Error())
}

func withCallTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		d = DefaultConfig().Timeout
	}
	return context.WithTimeout(ctx, d)
}
