package brave

import (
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
	braveSearchURL = "https://api.search.brave.com/res/v1/web/search"
	searchTimeout  = 15 * time.Second
	defaultCount   = 5
	maxCount       = 20
	maxRetries     = 3
)

type searchArgs struct {
	Query string `json:"query"`
	Count int    `json:"count,omitempty"`
}

// SearchDefinition returns the web_search tool definition for Brave Search.
func SearchDefinition() tool.Tool {
	return tool.Tool{
		Name:        "web_search",
		Description: "Search the web by keyword using Brave Search. Returns titles, URLs, and snippets for the top results.",
		Parameters: tool.NewParameterSchema(json.RawMessage(`{
			"type": "object",
			"properties": {
				"query": {"type": "string", "description": "Search query"},
				"count": {"type": "integer", "description": "Max number of results to return (default 5, max 20)"}
			},
			"required": ["query"]
		}`)),
		ReadOnly: true,
	}
}

func newSearchHandler(apiKey, baseURL string) func(ctx context.Context, raw json.RawMessage) (string, error) {
	client := &http.Client{Timeout: searchTimeout}

	return func(ctx context.Context, raw json.RawMessage) (string, error) {
		var args searchArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return "", fmt.Errorf("parsing args: %w", err)
		}

		if args.Query == "" {
			return "", fmt.Errorf("query is required")
		}

		count := args.Count
		if count <= 0 {
			count = defaultCount
		}
		if count > maxCount {
			count = maxCount
		}

		u, _ := url.Parse(baseURL)
		q := u.Query()
		q.Set("q", args.Query)
		q.Set("count", fmt.Sprintf("%d", count))
		u.RawQuery = q.Encode()

		resp, err := doWithRetry(client, func() (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
			if err != nil {
				return nil, err
			}
			req.Header.Set("X-Subscription-Token", apiKey)
			req.Header.Set("Accept", "application/json")
			return req, nil
		})
		if err != nil {
			return "", fmt.Errorf("search request: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return "", fmt.Errorf("brave search API returned %d: %s", resp.StatusCode, truncate(string(body), 200))
		}

		var data braveResponse
		if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
			return "", fmt.Errorf("decode response: %w", err)
		}

		return formatResults(data), nil
	}
}

type braveResponse struct {
	Web struct {
		Results []struct {
			Title       string `json:"title"`
			URL         string `json:"url"`
			Description string `json:"description"`
		} `json:"results"`
	} `json:"web"`
}

func formatResults(data braveResponse) string {
	if len(data.Web.Results) == 0 {
		return "No results found."
	}

	var b strings.Builder
	for i, r := range data.Web.Results {
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "[%d] %s\n%s\n%s", i+1, r.Title, r.URL, r.Description)
	}
	return b.String()
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
