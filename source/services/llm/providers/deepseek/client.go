package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"naokiagents/platform/llm"
	"naokiagents/platform/retry"
	"naokiagents/services/llm/providers/openaicompat"
)

type Client struct {
	cfg      Config
	http     *http.Client
	retryCfg retry.Config
}

var _ llm.Client = (*Client)(nil)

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

func (c *Client) Complete(ctx context.Context, messages []llm.Message, opts llm.CompleteOptions) (llm.CompleteResult, error) {
	ctx, cancel := withCompleteTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	model := c.resolveModel(opts.Model)
	req := chatRequest{
		Model:    model,
		Messages: toAPIMessages(messages),
		Stream:   false,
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
		return llm.CompleteResult{}, fmt.Errorf("deepseek: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (chatResponse, error) {
		return c.doHTTPCall(ctx, body)
	})
	if err != nil {
		return llm.CompleteResult{}, err
	}
	return fromCompleteResponse(resp, model)
}

func (c *Client) SendMessage(
	ctx context.Context,
	msgs []llm.Message,
	tools []llm.ToolSchema,
	opts llm.SendOptions,
) (llm.SendResponse, error) {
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
		return llm.SendResponse{}, fmt.Errorf("deepseek: marshal: %w", err)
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
		return llm.SendResponse{}, mapToSentinel(err)
	}
	return fromSendResponse(resp, model)
}

func (c *Client) ModelLimits(string) llm.ModelLimits {
	return llm.ModelLimits{}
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

func (c *Client) doStreamHTTPCall(ctx context.Context, body []byte, onDelta func(string), onToolStart func(id, name string)) (chatResponse, error) {
	url := c.cfg.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return chatResponse{}, fmt.Errorf("deepseek: build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return chatResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("deepseek: http: %v", err),
			Err:     err,
		}
	}
	defer httpResp.Body.Close()

	if httpResp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(httpResp.Body)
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
		return chatResponse{}, fmt.Errorf("deepseek: stream: %w", err)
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
	// Preserve caller cancellation / wall-clock so the agent loop can classify
	// budget stops instead of treating them as provider blips.
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var re *retry.Error
	if !errors.As(err, &re) {
		return errf(llm.ErrTransient, "deepseek: %v", err)
	}
	if re.Err != nil && (errors.Is(re.Err, context.Canceled) || errors.Is(re.Err, context.DeadlineExceeded)) {
		return re.Err
	}
	switch re.Class {
	case retry.ClassContextTooLong:
		return errf(llm.ErrContextTooLong, "%s", re.Error())
	case retry.ClassTransient, retry.ClassRateLimit, retry.ClassServerError, retry.ClassTimeout:
		return errf(llm.ErrTransient, "%s", re.Error())
	case retry.ClassUnauthorized, retry.ClassBadRequest, retry.ClassNotFound, retry.ClassPermanent:
		return errf(llm.ErrPermanent, "%s", re.Error())
	default:
		return errf(llm.ErrPermanent, "%s", re.Error())
	}
}

// withCompleteTimeout bounds a non-streaming Complete call. Streaming
// SendMessage is bounded by the caller's context (agent wall clock) only.
func withCompleteTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}
