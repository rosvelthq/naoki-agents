package tavily

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"naokiagents/service/core/domain/web"
	"naokiagents/service/core/ports/output"
)

const (
	defaultBaseURL   = "https://api.tavily.com/search"
	defaultTimeout   = 15 * time.Second
	defaultResultCap = 2048
	defaultCount     = 5
	maxCount         = 20
)

// Provider implements output.WebSearchProvider via Tavily API.
type Provider struct {
	apiKey     string
	baseURL    string
	maxContent int
	httpClient *http.Client
}

var _ output.WebSearchProvider = (*Provider)(nil)

// New creates a Tavily provider. apiKey is required.
func New(apiKey string) (*Provider, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("tavily websearch: api key is required")
	}
	return &Provider{
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    defaultBaseURL,
		maxContent: defaultResultCap,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}, nil
}

type tavilyRequest struct {
	APIKey        string `json:"api_key"`
	Query         string `json:"query"`
	MaxResults    int    `json:"max_results"`
	SearchDepth   string `json:"search_depth"`
	IncludeAnswer bool   `json:"include_answer"`
	IncludeRaw    bool   `json:"include_raw_content"`
}

type tavilyResponse struct {
	Results []struct {
		Title         string  `json:"title"`
		URL           string  `json:"url"`
		Content       string  `json:"content"`
		Score         float64 `json:"score"`
		PublishedDate string  `json:"published_date"`
	} `json:"results"`
}

// Search executes one Tavily query and returns normalized results.
func (p *Provider) Search(ctx context.Context, in output.WebSearchInput) ([]web.SearchResult, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, fmt.Errorf("tavily websearch: query is required")
	}
	count := in.Count
	if count <= 0 {
		count = defaultCount
	}
	if count > maxCount {
		count = maxCount
	}

	reqBody, err := json.Marshal(tavilyRequest{
		APIKey:        p.apiKey,
		Query:         in.Query,
		MaxResults:    count,
		SearchDepth:   "basic",
		IncludeAnswer: false,
		IncludeRaw:    false,
	})
	if err != nil {
		return nil, fmt.Errorf("tavily websearch: marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("tavily websearch: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tavily websearch: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("tavily websearch: unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var raw tavilyResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("tavily websearch: decode response: %w", err)
	}

	seen := map[string]struct{}{}
	out := make([]web.SearchResult, 0, len(raw.Results))
	for _, r := range raw.Results {
		u := strings.TrimSpace(r.URL)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}

		content := truncateRunes(strings.TrimSpace(r.Content), p.maxContent)
		score := r.Score
		var published *string
		if v := strings.TrimSpace(r.PublishedDate); v != "" {
			published = &v
		}

		out = append(out, web.SearchResult{
			Title:         strings.TrimSpace(r.Title),
			URL:           u,
			Content:       content,
			Score:         &score,
			Source:        "tavily",
			PublishedDate: published,
		})
	}
	return out, nil
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
