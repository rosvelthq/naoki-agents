package deepseek

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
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
	if cfg.vertexMode() {
		if cfg.Location != "global" {
			return nil, errors.New("deepseek: Vertex MaaS requires location global")
		}
		if cfg.TokenSource == nil {
			return nil, errors.New("deepseek: Vertex MaaS requires an OAuth token source")
		}
		cfg.BaseURL = fmt.Sprintf("https://aiplatform.googleapis.com/v1/projects/%s/locations/%s/endpoints/openapi", cfg.Project, cfg.Location)
	} else if cfg.APIKey == "" {
		return nil, errors.New("deepseek: API key or Vertex project/location is required")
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

func (c *Client) Complete(ctx context.Context, messages []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	ctx, cancel := withCallTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	model := c.resolveModel(opts.Model)
	req := chatRequest{
		Model:              c.wireModel(model),
		Messages:           toAPIMessages(messages),
		Stream:             false,
		Thinking:           c.thinking(model),
		ChatTemplateKwargs: c.chatTemplateKwargs(model),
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
		Model:              c.wireModel(model),
		Messages:           toAPIMessages(msgs),
		Tools:              toAPITools(tools),
		Stream:             streaming,
		Thinking:           c.thinking(model),
		ChatTemplateKwargs: c.chatTemplateKwargs(model),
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
		return output.LLMSendResponse{}, fmt.Errorf("deepseek: marshal: %w", err)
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
		return chatResponse{}, fmt.Errorf("deepseek: build request: %w", err)
	}
	if err := c.authorize(httpReq); err != nil {
		return chatResponse{}, err
	}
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
	if err := c.authorize(httpReq); err != nil {
		return chatResponse{}, err
	}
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
	httpResp.Body = retry.WithStreamIdleTimeout(httpResp.Body, 0)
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
		return errf(output.ErrLLMTransient, "deepseek: %v", err)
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

func (c *Client) wireModel(model string) string {
	if c.cfg.vertexMode() && !strings.HasPrefix(model, "deepseek-ai/") {
		return "deepseek-ai/" + model
	}
	return model
}

// Native DeepSeek retains the D6 disabled policy. Vertex ignores this field.
func (c *Client) thinking(string) *thinkingOpt {
	if c.cfg.vertexMode() {
		return nil
	}
	return thinkingDisabled
}

// Vertex reasoning is off unless requested: every catalog reasoning level
// turns it on, and no level sends an explicit off.
func (c *Client) chatTemplateKwargs(model string) map[string]any {
	if !c.cfg.vertexMode() {
		return nil
	}
	on := c.cfg.ReasoningDefault != nil && c.cfg.ReasoningDefault(model) != ""
	return map[string]any{"thinking": on}
}

func (c *Client) authorize(req *http.Request) error {
	token := c.cfg.APIKey
	if c.cfg.vertexMode() {
		var err error
		token, err = c.cfg.TokenSource()
		if err != nil {
			return fmt.Errorf("deepseek: OAuth token: %w", err)
		}
		if token == "" {
			return errors.New("deepseek: OAuth token is empty")
		}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}
