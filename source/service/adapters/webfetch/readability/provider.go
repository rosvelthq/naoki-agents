package readability

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"naokiagents/service/core/domain/web"
	"naokiagents/service/core/domain/web/safenet"
	"naokiagents/service/core/ports/output"
)

const (
	defaultTimeout      = 20 * time.Second
	defaultMaxChars     = 50_000
	hardMaxChars        = 200_000
	maxBodyBytes        = 2 << 20 // 2 MiB
	defaultExcerptChars = 300
)

var (
	reScript     = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reStyle      = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reTags       = regexp.MustCompile(`(?s)<[^>]+>`)
	reWhitespace = regexp.MustCompile(`\s+`)
	reTitle      = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// Provider implements output.WebFetchProvider.
type Provider struct {
	httpClient *http.Client
}

var _ output.WebFetchProvider = (*Provider)(nil)

// New constructs the fetch provider with a safe default HTTP client.
func New() *Provider {
	return &Provider{
		httpClient: safenet.Client(defaultTimeout),
	}
}

// Fetch resolves one URL and extracts normalized textual content.
func (p *Provider) Fetch(ctx context.Context, in output.WebFetchInput) (web.FetchResult, error) {
	rawURL := strings.TrimSpace(in.URL)
	if rawURL == "" {
		return web.FetchResult{}, fmt.Errorf("web fetch: url is required")
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return web.FetchResult{}, fmt.Errorf("web fetch: parse url: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return web.FetchResult{}, fmt.Errorf("web fetch: unsupported scheme %q", parsed.Scheme)
	}
	if err := safenet.CheckHost(ctx, parsed.Hostname()); err != nil {
		if errors.Is(err, safenet.ErrBlockedHost) {
			return web.FetchResult{}, fmt.Errorf("web fetch: blocked host %q", parsed.Hostname())
		}
		return web.FetchResult{}, fmt.Errorf("web fetch: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return web.FetchResult{}, fmt.Errorf("web fetch: build request: %w", err)
	}
	req.Header.Set("User-Agent", "naoki-agents/1.0 (+web_fetch)")
	req.Header.Set("Accept", "text/html,text/plain,application/json;q=0.9,*/*;q=0.5")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		return web.FetchResult{}, fmt.Errorf("web fetch: request failed: %w", err)
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return web.FetchResult{}, fmt.Errorf("web fetch: read body: %w", err)
	}
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	maxChars := in.MaxChars
	if maxChars <= 0 {
		maxChars = defaultMaxChars
	}
	if maxChars > hardMaxChars {
		maxChars = hardMaxChars
	}

	body := string(bodyBytes)
	title := ""
	content := body
	source := "raw"
	if looksLikeHTML(contentType, body) {
		title = parseHTMLTitle(body)
		content = stripHTML(body)
		source = "html_strip"
	}
	content = truncateRunes(content, maxChars)

	return web.FetchResult{
		URL:         rawURL,
		FinalURL:    finalURL,
		Title:       title,
		Content:     content,
		Excerpt:     truncateRunes(content, defaultExcerptChars),
		StatusCode:  resp.StatusCode,
		ContentType: contentType,
		Source:      source,
		FetchedAt:   time.Now().UTC(),
	}, nil
}

func parseHTMLTitle(s string) string {
	m := reTitle.FindStringSubmatch(s)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(html.UnescapeString(m[1]))
}

func stripHTML(s string) string {
	s = reScript.ReplaceAllString(s, " ")
	s = reStyle.ReplaceAllString(s, " ")
	s = reTags.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = reWhitespace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func looksLikeHTML(contentType, body string) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xhtml+xml") {
		return true
	}
	trim := strings.TrimSpace(body)
	return strings.HasPrefix(trim, "<!doctype html") || strings.HasPrefix(trim, "<html")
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
