package gemini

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

	"naokiagents/service/infrastructure/retry"
	"naokiagents/service/core/ports/output"
)

type Client struct {
	cfg      Config
	http     *http.Client
	retryCfg retry.Config
}

var _ output.LLMClient = (*Client)(nil)

func New(cfg Config) (*Client, error) {
	if cfg.APIKey == "" {
		return nil, errors.New("gemini: API key is required")
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultConfig().BaseURL
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = DefaultConfig().DefaultModel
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
	ctx, cancel := withCompleteTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	model := c.resolveModel(opts.Model)
	sysInstr, contents := toAPIContents(messages)
	req := generateRequest{
		Contents:          contents,
		SystemInstruction: sysInstr,
	}
	if opts.Temperature != 0 || opts.MaxTokens != 0 {
		req.GenerationConfig = &generationCfg{}
		if opts.Temperature != 0 {
			t := opts.Temperature
			req.GenerationConfig.Temperature = &t
		}
		if opts.MaxTokens != 0 {
			m := opts.MaxTokens
			req.GenerationConfig.MaxOutputTokens = &m
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return output.LLMCompleteResult{}, fmt.Errorf("gemini: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (generateResponse, error) {
		return c.doHTTPCall(ctx, model, body)
	})
	if err != nil {
		return output.LLMCompleteResult{}, err
	}
	return fromCompleteResponse(resp, model)
}

func (c *Client) SendMessage(
	ctx context.Context,
	msgs []output.LLMMessage,
	tools []output.ToolSchema,
	opts output.LLMSendOptions,
) (output.LLMSendResponse, error) {
	model := c.resolveModel(opts.Model)
	sysInstr, contents := toAPIContents(msgs)
	req := generateRequest{
		Contents:          contents,
		SystemInstruction: sysInstr,
		Tools:             toAPITools(tools),
	}
	if opts.Temperature != 0 || opts.MaxTokens != 0 {
		req.GenerationConfig = &generationCfg{}
		if opts.Temperature != 0 {
			t := opts.Temperature
			req.GenerationConfig.Temperature = &t
		}
		if opts.MaxTokens != 0 {
			m := opts.MaxTokens
			req.GenerationConfig.MaxOutputTokens = &m
		}
	}

	body, err := json.Marshal(req)
	if err != nil {
		return output.LLMSendResponse{}, fmt.Errorf("gemini: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (generateResponse, error) {
		return c.doHTTPCall(ctx, model, body)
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

// generateContentPath is the Vertex Express REST path for generateContent.
// Docs: aiplatform.googleapis.com/v1/publishers/google/models/{model}:generateContent
func generateContentPath(model string) string {
	return "/v1/publishers/google/models/" + model + ":generateContent"
}

// doHTTPCall posts to the Vertex Express generateContent endpoint.
// The model is embedded in the URL path, not the request body.
func (c *Client) doHTTPCall(ctx context.Context, model string, body []byte) (generateResponse, error) {
	url := strings.TrimRight(c.cfg.BaseURL, "/") + generateContentPath(model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return generateResponse{}, fmt.Errorf("gemini: build request: %w", err)
	}
	// Express API key auth — header avoids leaking the key in request logs/URLs.
	httpReq.Header.Set("x-goog-api-key", c.cfg.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	httpResp, err := c.http.Do(httpReq)
	if err != nil {
		return generateResponse{}, &retry.Error{
			Class:   retry.ClassifyConnError(err),
			Message: fmt.Sprintf("gemini: http: %v", err),
			Err:     err,
		}
	}
	respBody, err := io.ReadAll(httpResp.Body)
	httpResp.Body.Close()
	if err != nil {
		return generateResponse{}, &retry.Error{
			Class:   retry.ClassTransient,
			Message: fmt.Sprintf("gemini: read: %v", err),
			Err:     err,
		}
	}

	if httpResp.StatusCode != http.StatusOK {
		class := retry.ClassifyHTTPStatus(httpResp.StatusCode)
		msg := string(respBody)
		var apiErr apiError
		if json.Unmarshal(respBody, &apiErr) == nil && apiErr.Error.Message != "" {
			msg = fmt.Sprintf("gemini: %d: %s (%s)", httpResp.StatusCode, apiErr.Error.Message, apiErr.Error.Status)
			if apiErr.Error.Status == "RESOURCE_EXHAUSTED" {
				class = retry.ClassRateLimit
			}
			if retry.IsPromptTooLong(apiErr.Error.Message) {
				class = retry.ClassContextTooLong
			}
		} else {
			msg = fmt.Sprintf("gemini: unexpected status %d: %s", httpResp.StatusCode, msg)
		}
		return generateResponse{}, &retry.Error{
			Class:      class,
			StatusCode: httpResp.StatusCode,
			Message:    msg,
			RetryAfter: retry.ParseRetryAfter(httpResp.Header.Get("Retry-After")),
		}
	}

	var result generateResponse
	if err := json.Unmarshal(respBody, &result); err != nil {
		return generateResponse{}, fmt.Errorf("gemini: unmarshal response: %w", err)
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
		return errf(output.ErrLLMTransient, "gemini: %v", err)
	}
	if re.Err != nil && (errors.Is(re.Err, context.Canceled) || errors.Is(re.Err, context.DeadlineExceeded)) {
		return re.Err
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

func withCompleteTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, d)
}
