package main

import (
	"os"
	"strings"
)

// mergeEnviron returns base process env with overrides applied.
// Empty keys and keys containing '=' are skipped. Overrides win on conflict.
func mergeEnviron(base []string, overrides map[string]string) []string {
	if len(overrides) == 0 {
		return append([]string(nil), base...)
	}
	index := make(map[string]int, len(base)+len(overrides))
	out := make([]string, 0, len(base)+len(overrides))
	for _, kv := range base {
		key, _, ok := strings.Cut(kv, "=")
		if !ok || key == "" {
			continue
		}
		index[key] = len(out)
		out = append(out, kv)
	}
	for key, value := range overrides {
		if key == "" || strings.ContainsRune(key, '=') {
			continue
		}
		entry := key + "=" + value
		if i, ok := index[key]; ok {
			out[i] = entry
			continue
		}
		index[key] = len(out)
		out = append(out, entry)
	}
	return out
}

const defaultPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

func commandEnviron(overrides map[string]string) []string {
	base := os.Environ()
	// Firecracker init often starts guest-agent with an empty env (no PATH).
	// Bare commands like `sh` then fail LookPath; keep a sane default.
	if !environHasKey(base, "PATH") {
		if overrides == nil {
			overrides = map[string]string{"PATH": defaultPath}
		} else if _, ok := overrides["PATH"]; !ok {
			overrides = cloneStringMap(overrides)
			overrides["PATH"] = defaultPath
		}
	}
	return mergeEnviron(base, overrides)
}

func environHasKey(env []string, key string) bool {
	prefix := key + "="
	for _, kv := range env {
		if strings.HasPrefix(kv, prefix) {
			return true
		}
	}
	return false
}

func cloneStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
