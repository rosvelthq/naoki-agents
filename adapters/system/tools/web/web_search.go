package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"codara/core/lib/params"
	"codara/core/lib/tools"
)

const (
	braveSearchURL     = "https://api.search.brave.com/res/v1/web/search"
	webSearchTimeout   = 15 * time.Second
	webSearchMaxCount  = 20
	webSearchDefaultCount = 5
)

// braveWebResponse matches the Brave Search API web search response (subset we use).
type braveWebResponse struct {
	Web struct {
		Results []struct {
			Title       string `json:"title"`
			URL         string `json:"url"`
			Description string `json:"description"`
		} `json:"results"`
	} `json:"web"`
}

func webSearch(p map[string]interface{}) tools.Result {
	query := params.PStr(p, "query")
	if query == "" {
		return tools.Fail("web_search", "query is required")
	}
	apiKey := os.Getenv("BRAVE_API_KEY")
	if apiKey == "" {
		apiKey = os.Getenv("WEB_SEARCH_API_KEY")
	}
	if apiKey == "" {
		return tools.Fail("web_search", "web_search is not configured: set BRAVE_API_KEY or WEB_SEARCH_API_KEY (Brave Search API)")
	}

	count := params.PInt(p, "count", webSearchDefaultCount)
	if count <= 0 {
		count = webSearchDefaultCount
	}
	if count > webSearchMaxCount {
		count = webSearchMaxCount
	}

	u, _ := url.Parse(braveSearchURL)
	q := u.Query()
	q.Set("q", query)
	q.Set("count", fmt.Sprint(count))
	u.RawQuery = q.Encode()

	client := &http.Client{Timeout: webSearchTimeout}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return tools.Fail("web_search", "build request: %v", err)
	}
	req.Header.Set("X-Subscription-Token", apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return tools.Fail("web_search", "request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return tools.Fail("web_search", "API returned %d", resp.StatusCode)
	}

	var data braveWebResponse
	if err := json.NewDecoder(resp.Body).Decode(&data); err != nil {
		return tools.Fail("web_search", "decode response: %v", err)
	}

	var b strings.Builder
	for i, r := range data.Web.Results {
		if i > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString(fmt.Sprintf("[%d] %s\n%s\n%s", i+1, r.Title, r.URL, r.Description))
	}
	if b.Len() == 0 {
		return tools.Ok("web_search", "no results found for %q", query)
	}
	return tools.Ok("web_search", "%s", b.String())
}
