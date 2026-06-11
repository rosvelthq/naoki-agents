package uuid

import (
	"regexp"
	"strings"
)

var pattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// IsValid reports whether s is a canonical UUID string (8-4-4-4-12 hex, case-insensitive).
func IsValid(s string) bool {
	return pattern.MatchString(strings.TrimSpace(s))
}

// FilterStrings returns trimmed non-empty entries that pass [IsValid].
func FilterStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || !IsValid(s) {
			continue
		}
		out = append(out, s)
	}
	return out
}
