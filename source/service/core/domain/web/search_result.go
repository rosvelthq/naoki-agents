package web

// SearchResult is one normalized document candidate returned by web search.
type SearchResult struct {
	Title         string
	URL           string
	Content       string
	Score         *float64
	Source        string
	PublishedDate *string
	Thumbnail     *string
}
