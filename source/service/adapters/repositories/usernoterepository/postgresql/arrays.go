package postgresql

import "github.com/lib/pq"

// textArray never yields NULL: cardinality(NULL) is NULL and silently turns a
// filter into "match nothing".
func textArray(s []string) pq.StringArray {
	if s == nil {
		return pq.StringArray{}
	}
	return pq.StringArray(s)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
