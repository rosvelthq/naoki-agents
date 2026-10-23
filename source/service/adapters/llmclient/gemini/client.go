package gemini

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
	profile  EndpointProfile
	auth     AuthApplier
	caps     CapabilityResolver
	http     *http.Client
	retryCfg retry.Config
}

var _ output.LLMClient = (*Client)(nil)

func New(cfg Config) (*Client, error) {
	profile, err := ResolveProfile(cfg)
	if err != nil {
		return nil, err
	}
	if err := ensureRegionalTokenSource(&cfg, profile); err != nil {
		return nil, err
	}
	auth, err := authForProfile(cfg, profile)
	if err != nil {
		return nil, err
	}
	if cfg.DefaultModel == "" {
		cfg.DefaultModel = DefaultConfig().DefaultModel
	}
	caps := cfg.Caps
	if caps == nil {
		caps = DefaultCapabilities
	}
	return &Client{
		cfg:     cfg,
		profile: profile,
		auth:    auth,
		caps:    caps,
		http:    retry.NewHTTPClient(0),
		retryCfg: retry.Config{
			MaxRetries: cfg.MaxRetries,
			BaseDelay:  cfg.RetryBaseDelay,
			MaxDelay:   cfg.RetryMaxDelay,
		},
	}, nil
}

func ensureRegionalTokenSource(cfg *Config, profile EndpointProfile) error {
	if profile.Mode != ModeRegional {
		return nil
	}
	if cfg.AccessToken != "" || cfg.TokenSource != nil {
		return nil
	}
	ts, err := defaultADCTokenSource(context.Background())
	if err != nil {
		return fmt.Errorf("gemini: regional ADC: %w", err)
	}
	cfg.TokenSource = ts
	return nil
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
	sysInstr, contents := toAPIContents(messages)
	req := generateRequest{
		Contents:          contents,
		SystemInstruction: sysInstr,
		GenerationConfig:  c.generationConfig(model, opts.Temperature, opts.MaxTokens),
	}

	body, err := json.Marshal(req)
	if err != nil {
		return output.LLMCompleteResult{}, fmt.Errorf("gemini: marshal: %w", err)
	}

	resp, err := retry.WithRetry(ctx, c.retryCfg, classifyErr, func(ctx context.Context) (generateResponse, error) {
		return c.doHTTPCall(ctx, model, body)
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
	sysInstr, contents := toAPIContents(msgs)
	req := generateRequest{
		Contents:          contents,
		SystemInstruction: sysInstr,
		Tools:             toAPITools(tools),
		GenerationConfig:  c.generationConfig(model, opts.Temperature, opts.MaxTokens),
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

func (c *Client) generationConfig(model string, temperature float64, maxTokens int) *generationCfg {
	caps := c.caps.Resolve(model)
	if temperature == 0 && maxTokens == 0 && caps.ThinkingLevel == "" {
		return nil
	}
	cfg := &generationCfg{}
	if temperature != 0 {
		t := temperature
		cfg.Temperature = &t
	}
	if maxTokens != 0 {
		m := maxTokens
		cfg.MaxOutputTokens = &m
	}
	if caps.ThinkingLevel != "" {
		cfg.ThinkingConfig = &thinkingConfig{ThinkingLevel: caps.ThinkingLevel}
	}
	return cfg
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

// doHTTPCall posts to the profile's generateContent endpoint.
// The model is embedded in the URL path, not the request body.
func (c *Client) doHTTPCall(ctx context.Context, model string, body []byte) (generateResponse, error) {
	url := c.profile.BaseURL + c.profile.GenerateContentPath(model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return generateResponse{}, fmt.Errorf("gemini: build request: %w", err)
	}
	if err := c.auth.Apply(httpReq); err != nil {
		return generateResponse{}, err
	}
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
