package duckduckgo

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

	"github.com/andybalholm/cascadia"
	"golang.org/x/net/html"
)

const (
	ddgSearchURL  = "https://html.duckduckgo.com/html/"
	searchTimeout = 15 * time.Second
	defaultCount  = 5
	maxCount      = 20
	maxRetries    = 3
)

type searchArgs struct {
	Query string `json:"query"`
	Count int    `json:"count,omitempty"`
}

// SearchDefinition returns the web_search tool definition.
func SearchDefinition() tool.Tool {
	return tool.Tool{
		Name:        "web_search",
		Description: "Search the web by keyword. Returns titles, URLs, and snippets for the top results. Free, no API key required.",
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

func newSearchHandler(baseURL string) func(ctx context.Context, raw json.RawMessage) (string, error) {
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

		form := url.Values{}
		form.Set("q", args.Query)

		resp, err := doWithRetry(client, func() (*http.Request, error) {
			req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL, strings.NewReader(form.Encode()))
			if err != nil {
				return nil, err
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("User-Agent", "Naoki-Agent/1.0")
			return req, nil
		})
		if err != nil {
			return "", fmt.Errorf("search request: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			return "", fmt.Errorf("search returned %d: %s", resp.StatusCode, truncate(string(body), 200))
		}

		doc, err := html.Parse(resp.Body)
		if err != nil {
			return "", fmt.Errorf("parse HTML: %w", err)
		}

		results := parseResults(doc, count)
		if len(results) == 0 {
			return "No results found.", nil
		}

		var b strings.Builder
		for i, r := range results {
			if i > 0 {
				b.WriteString("\n\n")
			}
			fmt.Fprintf(&b, "[%d] %s\n%s\n%s", i+1, r.title, r.url, r.snippet)
		}
		return b.String(), nil
	}
}

type searchResult struct {
	title   string
	url     string
	snippet string
}

var (
	resultSel  = cascadia.MustCompile(".result")
	titleSel   = cascadia.MustCompile(".result__a")
	snippetSel = cascadia.MustCompile(".result__snippet")
)

func parseResults(doc *html.Node, max int) []searchResult {
	nodes := cascadia.QueryAll(doc, resultSel)

	var results []searchResult
	for _, node := range nodes {
		if len(results) >= max {
			break
		}

		titleNodes := cascadia.QueryAll(node, titleSel)
		snippetNodes := cascadia.QueryAll(node, snippetSel)

		if len(titleNodes) == 0 {
			continue
		}

		title := textContent(titleNodes[0])
		href := getAttr(titleNodes[0], "href")
		snippet := ""
		if len(snippetNodes) > 0 {
			snippet = textContent(snippetNodes[0])
		}

		// DuckDuckGo wraps URLs in a redirect; extract the actual URL.
		if u, err := url.Parse(href); err == nil {
			if actual := u.Query().Get("uddg"); actual != "" {
				href = actual
			}
		}

		if title == "" || href == "" {
			continue
		}

		results = append(results, searchResult{
			title:   strings.TrimSpace(title),
			url:     href,
			snippet: strings.TrimSpace(snippet),
		})
	}
	return results
}

func textContent(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	return b.String()
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
