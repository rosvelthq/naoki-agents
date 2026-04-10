package web

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	readability "github.com/go-shiori/go-readability"
	"naokiagents/core/domain/tool"
)

const (
	fetchTimeout        = 30 * time.Second
	defaultFetchMaxChar = 50000
	fetchBodyLimit      = 2 * 1024 * 1024 // 2 MB raw body cap
)

type fetchArgs struct {
	URL      string `json:"url"`
	MaxChars int    `json:"max_chars,omitempty"`
}

// FetchDefinition returns the web_fetch tool definition.
func FetchDefinition() tool.Tool {
	return tool.Tool{
		Name:        "web_fetch",
		Description: "Fetch a URL via HTTP GET and return readable text extracted from the HTML. Output is truncated to avoid blowing the context window.",
		ReadOnly:    true,
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"url":       {"type": "string", "description": "URL to fetch (must use http or https)"},
				"max_chars": {"type": "integer", "description": "Max characters to return (default 50000)"}
			},
			"required": ["url"]
		}`)),
	}
}

// NewFetchHandler creates a web fetch handler that extracts readable content from URLs.
func NewFetchHandler() func(ctx context.Context, raw json.RawMessage) (string, error) {
	client := &http.Client{Timeout: fetchTimeout}

	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args fetchArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		if args.URL == "" {
			return "", fmt.Errorf("url is required")
		}
		parsedURL, err := url.Parse(args.URL)
		if err != nil {
			return "", fmt.Errorf("invalid url: %w", err)
		}
		if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
			return "", fmt.Errorf("url must use http or https")
		}

		maxChars := args.MaxChars
		if maxChars <= 0 {
			maxChars = defaultFetchMaxChar
		}

		resp, err := doWithRetry(client, func() (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, args.URL, nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("User-Agent", "Naoki-Agent/1.0")
			return req, nil
		})
		if err != nil {
			return "", fmt.Errorf("request failed: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("got status %d for %s", resp.StatusCode, args.URL)
		}

		body, err := io.ReadAll(io.LimitReader(resp.Body, fetchBodyLimit))
		if err != nil {
			return "", fmt.Errorf("read body: %w", err)
		}

		article, err := readability.FromReader(bytes.NewReader(body), parsedURL)
		if err != nil {
			// Fallback: return raw body truncated
			text := string(body)
			if len(text) > maxChars {
				text = text[:maxChars] + "\n\n... (truncated)"
			}
			return text, nil
		}

		text := strings.TrimSpace(article.TextContent)
		if text == "" {
			text = article.Title
			if article.Excerpt != "" {
				text += "\n\n" + article.Excerpt
			}
		}
		if text == "" {
			text = "(no readable text extracted)"
		}
		if len(text) > maxChars {
			text = text[:maxChars] + fmt.Sprintf("\n\n... (truncated, %d chars total)", len(article.TextContent))
		}
		return text, nil
	}
}
