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

	"naokiagents/service/core/domain/web"
	"naokiagents/service/core/ports/output"
)

const (
	defaultBaseURL   = "https://api.search.brave.com/res/v1/web/search"
	defaultTimeout   = 15 * time.Second
	defaultResultCap = 2048
	defaultCount     = 5
	maxCount         = 20
)

// Provider implements output.WebSearchProvider over Brave Search API.
type Provider struct {
	apiKey     string
	baseURL    string
	maxContent int
	httpClient *http.Client
}

var _ output.WebSearchProvider = (*Provider)(nil)

// New creates a Brave provider. apiKey is required.
func New(apiKey string) (*Provider, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("brave websearch: api key is required")
	}
	return &Provider{
		apiKey:     strings.TrimSpace(apiKey),
		baseURL:    defaultBaseURL,
		maxContent: defaultResultCap,
		httpClient: &http.Client{Timeout: defaultTimeout},
	}, nil
}

// Search executes one Brave query and returns normalized results.
func (p *Provider) Search(ctx context.Context, in output.WebSearchInput) ([]web.SearchResult, error) {
	return p.search(ctx, in)
}

type braveResponse struct {
	Web struct {
		Results []struct {
			Title         string   `json:"title"`
			URL           string   `json:"url"`
			Description   string   `json:"description"`
			ExtraSnippets []string `json:"extra_snippets"`
			PageAge       string   `json:"page_age"`
			Thumbnail     struct {
				Src string `json:"src"`
			} `json:"thumbnail"`
		} `json:"results"`
	} `json:"web"`
}

func (p *Provider) search(ctx context.Context, in output.WebSearchInput) ([]web.SearchResult, error) {
	if strings.TrimSpace(in.Query) == "" {
		return nil, fmt.Errorf("brave websearch: query is required")
	}
	count := in.Count
	if count <= 0 {
		count = defaultCount
	}
	if count > maxCount {
		count = maxCount
	}

	u, err := url.Parse(p.baseURL)
	if err != nil {
		return nil, fmt.Errorf("brave websearch: parse base url: %w", err)
	}
	q := u.Query()
	q.Set("q", in.Query)
	q.Set("count", fmt.Sprintf("%d", count))
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("brave websearch: build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", p.apiKey)

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("brave websearch: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("brave websearch: unexpected status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var raw braveResponse
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("brave websearch: decode response: %w", err)
	}

	seen := map[string]struct{}{}
	out := make([]web.SearchResult, 0, len(raw.Web.Results))
	for _, r := range raw.Web.Results {
		u := strings.TrimSpace(r.URL)
		if u == "" {
			continue
		}
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}

		content := strings.TrimSpace(strings.Join(append([]string{r.Description}, r.ExtraSnippets...), "\n"))
		content = truncateRunes(content, p.maxContent)

		var published *string
		if v := strings.TrimSpace(r.PageAge); v != "" {
			published = &v
		}
		var thumb *string
		if v := strings.TrimSpace(r.Thumbnail.Src); v != "" {
			thumb = &v
		}
		out = append(out, web.SearchResult{
			Title:         strings.TrimSpace(r.Title),
			URL:           u,
			Content:       content,
			Source:        "brave",
			PublishedDate: published,
			Thumbnail:     thumb,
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
