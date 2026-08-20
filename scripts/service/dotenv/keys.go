package main

import (
	"strings"
)

// normalizeLookupKey accepts INTERNAL__FOO or INTERNAL:FOO (':' ≡ '__').
func normalizeLookupKey(key string) string {
	key = strings.TrimSpace(key)
	key = strings.ReplaceAll(key, ":", "__")
	for strings.Contains(key, "____") {
		key = strings.ReplaceAll(key, "____", "__")
	}
	return normalizeEnvKey(key)
}

func pathSegments(key string) []string {
	key = normalizeLookupKey(key)
	if key == "" {
		return nil
	}
	parts := strings.Split(key, "__")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	return out
}
