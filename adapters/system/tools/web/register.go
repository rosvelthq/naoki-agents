package web

import "codara/core/lib/tools"

// RegisterWeb adds web tools (web_fetch, http_request, web_search) to the sink.
func RegisterWeb(sink tools.Sink) {
	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "web_fetch",
			Category:    "web",
			Description: "Fetch a URL via HTTP GET and return readable text extracted from the HTML. Output is truncated to avoid blowing the context window.",
			Parameters: []tools.Param{
				{Name: "url", Type: "string", Description: "URL to fetch (e.g. https://example.com/page).", Required: true},
				{Name: "max_chars", Type: "integer", Description: "Max characters to return (default 50000)."},
			},
		},
		Execute: webFetch,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "http_request",
			Category:    "web",
			Description: "Send an HTTP request (method, URL, optional headers and body). Use for API testing. By default, requests to private/internal IPs and localhost are blocked; set allow_internal to true to permit (e.g. for localhost servers).",
			Parameters: []tools.Param{
				{Name: "method", Type: "string", Description: "HTTP method (GET, POST, PUT, PATCH, DELETE, etc.).", Required: true},
				{Name: "url", Type: "string", Description: "Full URL to request.", Required: true},
				{Name: "body", Type: "string", Description: "Request body (optional)."},
				{Name: "headers", Type: "string", Description: "JSON object of header names to values, e.g. {\"Content-Type\": \"application/json\"}."},
				{Name: "allow_internal", Type: "boolean", Description: "If true, allow requests to localhost and private IPs (default false)."},
			},
		},
		Execute: httpRequest,
	})

	sink.Add(tools.Tool{
		Spec: tools.Spec{
			Name:        "web_search",
			Category:    "web",
			Description: "Search the web by keyword. Requires BRAVE_API_KEY or WEB_SEARCH_API_KEY (Brave Search API). If not set, returns an error that web_search is not configured.",
			Parameters: []tools.Param{
				{Name: "query", Type: "string", Description: "Search query.", Required: true},
				{Name: "count", Type: "integer", Description: "Max number of results to return (default 5, max 20)."},
			},
		},
		Execute: webSearch,
	})
}
