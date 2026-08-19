package env

import (
	"os"
	"strings"

	"naokiagents/service/core/domain/appvars"
)

// ResolveKey maps colon paths to canonical flat env keys (always UPPER).
// PRESENTATION:API:PORT → PRESENTATION__API__PORT. Keys without colons pass through uppercased.
func ResolveKey(name string) string {
	return appvars.CanonicalKey(name)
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
	envVal, inEnv := os.LookupEnv(key)
	if inEnv && strings.TrimSpace(envVal) == "" {
		inEnv = false
	}
	ov, inOv := registry().Lookup(key)
	if inOv && ov.Override {
		return ov.Value, true
	}
	if inEnv {
		return envVal, true
	}
	if inOv {
		return ov.Value, true
	}
	return "", false
}
