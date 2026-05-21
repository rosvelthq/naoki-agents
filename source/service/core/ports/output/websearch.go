package output

import (
	"context"

	"naokiagents/service/core/domain/web"
)

// WebSearchInput configures one web-search request.
type WebSearchInput struct {
	Query string
	Count int
}

// WebSearchProvider discovers web results for a query.
type WebSearchProvider interface {
	Search(ctx context.Context, in WebSearchInput) ([]web.SearchResult, error)
}
