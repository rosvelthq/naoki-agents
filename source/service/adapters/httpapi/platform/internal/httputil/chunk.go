package httputil

import (
	"net/http"
	"strconv"
)

const (
	defaultLimit = 20
	maxLimit     = 1000
)

// Chunk represents a paginated response.
type Chunk[T any] struct {
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
	Total  int `json:"total"`
	Items  []T `json:"items"`
}

// PaginationFromRequest extracts offset and limit from query parameters.
// Defaults: offset=0, limit=20. Max limit=1000.
func PaginationFromRequest(r *http.Request) (offset, limit int) {
	offset = intQuery(r, "offset", 0)
	limit = intQuery(r, "limit", defaultLimit)

	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return offset, limit
}

func intQuery(r *http.Request, key string, fallback int) int {
	s := r.URL.Query().Get(key)
	if s == "" {
		return fallback
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return v
}
