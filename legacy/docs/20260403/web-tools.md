# Web tools

Naoki includes three web tools that give the agent the ability to search for information, read web pages, and make HTTP requests during issue resolution.

## Tools

### `web_search`

Keyword search powered by DuckDuckGo (free, no API key required). Returns titles, URLs, and snippets.

| Parameter | Type    | Required | Description                          |
|-----------|---------|----------|--------------------------------------|
| `query`   | string  | yes      | Search query                         |
| `count`   | integer | no       | Max results to return (default 5, max 20) |

Always available — no configuration needed. When `NAOKI_ENVS__BRAVE_SEARCH_API_KEY` is set, Brave Search transparently replaces DuckDuckGo for higher-quality results (see [Brave Search upgrade](#brave-search-upgrade) below).

### `web_fetch`

Fetches a URL and extracts readable text using [go-readability](https://github.com/go-shiori/go-readability). Useful for reading documentation, blog posts, and reference pages found via `web_search`.

| Parameter   | Type    | Required | Description                              |
|-------------|---------|----------|------------------------------------------|
| `url`       | string  | yes      | URL to fetch (http or https only)        |
| `max_chars` | integer | no       | Max characters to return (default 50,000) |

Output is truncated to protect the context window. Falls back to raw body if readability extraction fails.

### `http_request`

General-purpose HTTP client for API calls and testing. Supports any method, custom headers, and request bodies.

| Parameter        | Type    | Required | Description                                                  |
|------------------|---------|----------|--------------------------------------------------------------|
| `method`         | string  | yes      | HTTP method (GET, POST, PUT, PATCH, DELETE, etc.)            |
| `url`            | string  | yes      | Full URL                                                     |
| `body`           | string  | no       | Request body                                                 |
| `headers`        | string  | no       | JSON object of headers, e.g. `{"Content-Type": "application/json"}` |
| `allow_internal` | boolean | no       | Allow requests to localhost/private IPs (default false)      |

Response bodies are capped at 100 KB.

## Security

- **SSRF protection**: `http_request` blocks requests to localhost and private IP ranges (10.x, 172.16-31.x, 192.168.x, ::1, fc00::/7) by default. Set `allow_internal: true` to override.
- **Scheme validation**: `web_fetch` only allows `http` and `https` schemes.
- **Retry with backoff**: All tools retry on 429 (rate limit) and 5xx errors with exponential backoff and jitter, up to 3 attempts.

## Brave Search upgrade

The default DuckDuckGo search works without any setup. For better result quality, you can upgrade to [Brave Search](https://brave.com/search/api/) by setting the API key:

```bash
export NAOKI_ENVS__BRAVE_SEARCH_API_KEY=your-key-here
```

When the key is present, the Brave adapter's `web_search` transparently overrides the free DuckDuckGo implementation via the composite provider. No code changes needed — same tool name, same parameters, better results.

Brave Search requires a credit card on file (even for the free tier of 2,000 queries/month).

## Architecture

The web tools follow hexagonal architecture. Local tools live in `platform/web/`, while search providers are standalone adapters — each an external service with its own module and `ports.ToolProvider` implementation:

```
src/adapters/toolprovider/
├── platform/web/              ← Local web tools (always available, no API key)
│   ├── fetch.go               # web_fetch with readability extraction
│   ├── http_request.go        # http_request with SSRF protection
│   ├── client.go              # HTTP retry logic with exponential backoff
│   ├── sandbox.go             # Private IP detection
│   └── *_test.go
│
├── duckduckgo/                       ← DuckDuckGo search adapter (free, default)
│   ├── provider.go            # Standalone ToolProvider
│   ├── search.go              # web_search via DuckDuckGo HTML
│   ├── retry.go               # HTTP retry logic
│   └── *_test.go
│
└── brave/                     ← Brave Search adapter (paid, optional)
    ├── provider.go            # Standalone ToolProvider
    ├── search.go              # web_search via Brave Search API
    ├── retry.go               # HTTP retry logic
    └── *_test.go
```

- `platform/web/` is registered via `RegisterWebTools(provider)` — always available.
- `duckduckgo/` is the default search provider — free, no API key, no setup.
- `brave/` replaces `duckduckgo/` when `NAOKI_ENVS__BRAVE_SEARCH_API_KEY` is set.
- The wiring layer (`wire.go`) picks one search provider and composes it into the tool chain alongside platform tools.
