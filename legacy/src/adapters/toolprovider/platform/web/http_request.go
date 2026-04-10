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

	"naokiagents/core/domain/tool"
)

const (
	httpReqTimeout     = 30 * time.Second
	httpResponseLimit  = 100 * 1024 // 100 KB response body cap
)

type httpRequestArgs struct {
	Method        string `json:"method"`
	URL           string `json:"url"`
	Body          string `json:"body,omitempty"`
	Headers       string `json:"headers,omitempty"`
	AllowInternal bool   `json:"allow_internal,omitempty"`
}

// HTTPRequestDefinition returns the http_request tool definition.
func HTTPRequestDefinition() tool.Tool {
	return tool.Tool{
		Name:        "http_request",
		Description: "Send an HTTP request (any method, URL, optional headers and body). Use for API calls and testing. By default, requests to private/internal IPs and localhost are blocked; set allow_internal to true to permit.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"method":         {"type": "string", "description": "HTTP method (GET, POST, PUT, PATCH, DELETE, etc.)"},
				"url":            {"type": "string", "description": "Full URL to request"},
				"body":           {"type": "string", "description": "Request body (optional)"},
				"headers":        {"type": "string", "description": "JSON object of header names to values, e.g. {\"Content-Type\": \"application/json\"}"},
				"allow_internal": {"type": "boolean", "description": "If true, allow requests to localhost and private IPs (default false)"}
			},
			"required": ["method", "url"]
		}`)),
	}
}

// NewHTTPRequestHandler creates a handler for arbitrary HTTP requests with SSRF protection.
func NewHTTPRequestHandler() func(ctx context.Context, raw json.RawMessage) (string, error) {
	client := &http.Client{Timeout: httpReqTimeout}

	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args httpRequestArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		method := strings.TrimSpace(strings.ToUpper(args.Method))
		if method == "" {
			return "", fmt.Errorf("method is required")
		}
		if args.URL == "" {
			return "", fmt.Errorf("url is required")
		}
		if _, err := url.Parse(args.URL); err != nil {
			return "", fmt.Errorf("invalid url: %w", err)
		}

		if !args.AllowInternal && hostIsInternal(args.URL) {
			return "", fmt.Errorf("request to private/localhost is not allowed (set allow_internal to true to permit)")
		}

		headers := make(map[string]string)
		if args.Headers != "" {
			if err := json.Unmarshal([]byte(args.Headers), &headers); err != nil {
				return "", fmt.Errorf("headers must be a JSON object: %w", err)
			}
		}

		resp, err := doWithRetry(client, func() (*http.Request, error) {
			var bodyReader io.Reader
			if args.Body != "" {
				bodyReader = bytes.NewReader([]byte(args.Body))
			}
			req, err := http.NewRequestWithContext(ctx, method, args.URL, bodyReader)
			if err != nil {
				return nil, err
			}
			for k, v := range headers {
				req.Header.Set(k, v)
			}
			return req, nil
		})
		if err != nil {
			return "", fmt.Errorf("request failed: %w", err)
		}
		defer resp.Body.Close()

		respBody, err := io.ReadAll(io.LimitReader(resp.Body, httpResponseLimit))
		if err != nil {
			return "", fmt.Errorf("read response: %w", err)
		}
		truncated := ""
		if resp.ContentLength > 0 && int64(len(respBody)) >= httpResponseLimit {
			truncated = "\n\n... (response truncated)"
		}

		var out strings.Builder
		fmt.Fprintf(&out, "Status: %d %s\n", resp.StatusCode, resp.Status)
		for k, v := range resp.Header {
			if len(v) > 0 {
				fmt.Fprintf(&out, "%s: %s\n", k, strings.Join(v, ", "))
			}
		}
		out.WriteString("\n")
		out.Write(respBody)
		out.WriteString(truncated)
		return out.String(), nil
	}
}
