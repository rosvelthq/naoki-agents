package main

import "strings"

func normalizeEnvKey(key string) string {
	return strings.ToUpper(strings.TrimSpace(key))
}

// migrateEnvMap uppercases env keys from parsed config files. No alias remapping.
func migrateEnvMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return map[string]string{}
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[normalizeEnvKey(k)] = v
	}
	return out
}
