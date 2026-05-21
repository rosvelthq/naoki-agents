package web

import "time"

// FetchResult is the normalized payload returned by web fetch.
type FetchResult struct {
	URL           string
	FinalURL      string
	Title         string
	Content       string
	Excerpt       string
	StatusCode    int
	ContentType   string
	PublishedDate *string
	Source        string
	FetchedAt     time.Time
}
