package output

import (
	"context"

	"naokiagents/service/core/domain/web"
)

// WebFetchInput configures one web-fetch request.
type WebFetchInput struct {
	URL      string
	MaxChars int
}

// WebFetchProvider fetches and extracts content from one URL.
type WebFetchProvider interface {
	Fetch(ctx context.Context, in WebFetchInput) (web.FetchResult, error)
}
