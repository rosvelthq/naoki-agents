package env

import (
	"os"
	"strings"
)

// ResolveKey maps colon paths to canonical flat env keys (always UPPER).
// PRESENTATION:API:PORT → PRESENTATION__API__PORT. Keys without colons pass through uppercased.
func ResolveKey(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if strings.Contains(name, ":") {
		parts := strings.Split(name, ":")
		for i, part := range parts {
			parts[i] = normalizeKeySegment(part)
		}
		return strings.Join(parts, "__")
	}
	return strings.ToUpper(name)
}

func normalizeKeySegment(segment string) string {
	segment = strings.TrimSpace(segment)
	segment = strings.ReplaceAll(segment, "-", "_")
	return strings.ToUpper(segment)
}

func lookupEnv(name string) (string, bool) {
	key := ResolveKey(name)
	if value, ok := lookupExact(key); ok {
		return value, true
	}
	if key != name {
		if value, ok := lookupExact(name); ok {
			return value, true
		}
	}
	return "", false
}

func lookupExact(key string) (string, bool) {
	value, ok := os.LookupEnv(key)
	if !ok {
		return "", false
	}
	if strings.TrimSpace(value) == "" {
		return "", false
	}
	return value, true
}
