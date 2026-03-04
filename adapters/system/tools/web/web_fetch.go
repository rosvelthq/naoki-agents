package web

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	readability "github.com/go-shiori/go-readability"
	"codara/core/lib/params"
	"codara/core/lib/tools"
)

const (
	defaultWebFetchMaxChars = 50000
	webFetchTimeout         = 30 * time.Second
)

func webFetch(p map[string]interface{}) tools.Result {
	rawURL := params.PStr(p, "url")
	if rawURL == "" {
		return tools.Fail("web_fetch", "url is required")
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return tools.Fail("web_fetch", "invalid url: %v", err)
	}
	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		return tools.Fail("web_fetch", "url must use http or https")
	}
	maxChars := params.PInt(p, "max_chars", defaultWebFetchMaxChars)
	if maxChars <= 0 {
		maxChars = defaultWebFetchMaxChars
	}

	client := &http.Client{Timeout: webFetchTimeout}
	resp, err := doWithRetry(client, func() (*http.Request, error) {
		r, e := http.NewRequest(http.MethodGet, rawURL, nil)
		if e != nil {
			return nil, e
		}
		r.Header.Set("User-Agent", "Codara-Agent/1.0")
		return r, nil
	})
	if err != nil {
		return tools.Fail("web_fetch", "request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return tools.Fail("web_fetch", "got status %d for %s", resp.StatusCode, rawURL)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024)) // cap at 2MB raw
	if err != nil {
		return tools.Fail("web_fetch", "read body: %v", err)
	}

	article, err := readability.FromReader(bytes.NewReader(body), parsedURL)
	if err != nil {
		// Fallback: return raw body truncated (e.g. not article-like)
		text := string(body)
		if len(text) > maxChars {
			text = text[:maxChars] + "\n\n... (truncated)"
		}
		return tools.Ok("web_fetch", "%s", text)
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
		text = text[:maxChars] + "\n\n... (truncated, " + fmt.Sprint(len(article.TextContent)) + " chars total)"
	}
	return tools.Ok("web_fetch", "%s", text)
}
